"""Check the provider release contract and validate CRs against shipped CRD schemas."""

import json
from pathlib import Path
import sys

import jsonschema
import yaml

from release_version import parse_version

REPOSITORY = "https://github.com/marxlnfcs/cluster-api-provider-proxmox-lxc"
IMAGE = "ghcr.io/marxlnfcs/cluster-api-provider-proxmox-lxc"
PROVIDER = "proxmox-lxc"
NAMESPACE = "caplxc-system"
GROUP = "infrastructure.cluster.x-k8s.io"
CONTRACT = "v1beta2"
API_VERSION = "v1alpha1"
INFRASTRUCTURE_RESOURCES = {
    "ProxmoxLxcCluster": "proxmoxlxcclusters",
    "ProxmoxLxcClusterTemplate": "proxmoxlxcclustertemplates",
    "ProxmoxLxcMachine": "proxmoxlxcmachines",
    "ProxmoxLxcMachineTemplate": "proxmoxlxcmachinetemplates",
}


def documents(path):
    return [doc for doc in yaml.safe_load_all(Path(path).read_text(encoding="utf-8")) if doc]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def crd_schema(crds, api_version, kind):
    group, version = api_version.split("/")
    for crd in crds:
        spec = crd["spec"]
        if spec["group"] == group and spec["names"]["kind"] == kind:
            for candidate in spec["versions"]:
                if candidate["name"] == version and candidate["served"]:
                    return candidate["schema"]["openAPIV3Schema"]
    raise ValueError(f"No served CRD schema for {api_version} {kind}")


def validate_object(obj, crds):
    jsonschema.Draft7Validator(crd_schema(crds, obj["apiVersion"], obj["kind"])).validate(obj)


def validate_examples(operator_crd):
    example_ns, provider = documents("examples/operator-infrastructure-provider.yaml")
    validate_object(provider, documents(operator_crd))
    require(
        example_ns["kind"] == "Namespace"
        and example_ns["metadata"]["name"] == provider["metadata"]["namespace"] == NAMESPACE
        and provider["metadata"]["name"] == PROVIDER,
        "Expected the CAPLXC InfrastructureProvider and namespace",
    )
    spec = provider["spec"]
    parse_version(spec["version"])
    components_url = f"{REPOSITORY}/releases/{spec['version']}/infrastructure-components.yaml"
    require(spec["fetchConfig"] == {"url": components_url}, "Wrong Operator components URL")
    require(spec["configSecret"] == {"name": "caplxc-proxmox-settings"}, "Wrong Operator settings Secret")
    helm_values, = documents("examples/operator-helm-values.yaml")
    infrastructure = helm_values["infrastructure"]
    require(
        infrastructure == {PROVIDER: {"namespace": NAMESPACE, "createNamespace": False, **spec}},
        "Helm values must match the CAPLXC Operator example",
    )
    rke2_release = "https://github.com/rancher/cluster-api-provider-rke2/releases"
    for key, asset in (("bootstrap", "bootstrap-components.yaml"), ("controlPlane", "control-plane-components.yaml")):
        rke2 = helm_values[key]["rke2"]
        require(rke2["fetchConfig"] == {"url": f"{rke2_release}/{rke2['version']}/{asset}"}, f"Wrong RKE2 {key} components URL")
    example, = documents("examples/clusterctl.yaml")
    require(example["providers"] == [{
        "name": PROVIDER,
        "type": "InfrastructureProvider",
        "url": components_url,
    }], "clusterctl and the Operator must use the same components URL")


def validate_components(release_dir, version, cert_manager_crds, kubernetes_openapi):
    components = documents(release_dir / "infrastructure-components.yaml")
    require(
        all(doc["metadata"]["labels"]["cluster.x-k8s.io/provider"] == f"infrastructure-{PROVIDER}" for doc in components),
        "All components must carry the CAPLXC provider label",
    )
    require(
        [doc["metadata"]["name"] for doc in components if doc["kind"] == "Namespace"] == [NAMESPACE],
        "Expected only the CAPLXC provider namespace",
    )
    deployments = [doc for doc in components if doc["kind"] == "Deployment"]
    deployment, = deployments
    manager, = deployment["spec"]["template"]["spec"]["containers"]
    require(deployment["metadata"]["namespace"] == NAMESPACE, "Wrong controller namespace")
    require(manager["image"] == f"{IMAGE}:{version}", "Wrong versioned GHCR controller image")
    secrets = {doc["metadata"]["name"] for doc in components if doc["kind"] == "Secret"}
    require(
        all(item["valueFrom"]["secretKeyRef"]["name"] in secrets for item in manager["env"] if "valueFrom" in item),
        "Controller references an absent credentials Secret",
    )
    services = {(doc["metadata"]["namespace"], doc["metadata"]["name"]) for doc in components if doc["kind"] == "Service"}
    crds = [doc for doc in components if doc["kind"] == "CustomResourceDefinition"]
    crd_validator = jsonschema.Draft7Validator({
        "$ref": "#/components/schemas/io.k8s.apiextensions-apiserver.pkg.apis.apiextensions.v1.CustomResourceDefinition",
        "components": kubernetes_openapi["components"],
    })
    require(len(crds) == len(INFRASTRUCTURE_RESOURCES), "Expected four CAPLXC CRDs")
    require(
        {crd["spec"]["names"]["kind"]: crd["spec"]["names"]["plural"] for crd in crds} == INFRASTRUCTURE_RESOURCES,
        "Expected the distinct ProxmoxLxc kinds and resource names",
    )
    for crd in crds:
        crd_validator.validate(crd)
        spec = crd["spec"]
        name = crd["metadata"]["name"]
        require(spec["group"] == GROUP and name == f"{spec['names']['plural']}.{GROUP}", f"Wrong CRD group or name in {name}")
        require(crd["metadata"]["labels"].get(f"cluster.x-k8s.io/{CONTRACT}") == API_VERSION, f"Missing contract label in {name}")
        versions = spec["versions"]
        require(
            len(versions) == 1 and versions[0]["name"] == API_VERSION and versions[0]["served"] and versions[0]["storage"],
            f"{name} must serve and store only {API_VERSION}",
        )
        require(spec.get("conversion", {}).get("strategy", "None") == "None", f"Unexpected conversion webhook in {name}")

    for doc in components:
        kind = doc["kind"]
        if doc["apiVersion"] == "cert-manager.io/v1":
            validate_object(doc, cert_manager_crds)
        if kind in {"ValidatingWebhookConfiguration", "MutatingWebhookConfiguration"}:
            for webhook in doc["webhooks"]:
                service = webhook["clientConfig"]["service"]
                require((service["namespace"], service["name"]) in services, f"{kind} references an absent Service")
                require(
                    all(
                        rule["apiGroups"] == [GROUP]
                        and rule["apiVersions"] == [API_VERSION]
                        and set(rule["resources"]) <= set(INFRASTRUCTURE_RESOURCES.values())
                        for rule in webhook["rules"]
                    ),
                    f"{kind} must match only CAPLXC resources in {GROUP}/{API_VERSION}",
                )
    return crds


def validate_release(version, release_dir, operator_crd, cert_manager_crd_file, kubernetes_schema, cluster_yaml):
    major, minor, _, _ = parse_version(version)
    metadata, = documents(release_dir / "metadata.yaml")
    require(metadata["apiVersion"] == "clusterctl.cluster.x-k8s.io/v1alpha3" and metadata["kind"] == "Metadata", "Invalid clusterctl metadata")
    matches = [series["contract"] for series in metadata["releaseSeries"] if (series["major"], series["minor"]) == (major, minor)]
    require(matches == [CONTRACT], f"{version} must map to {CONTRACT} in metadata.yaml")
    validate_examples(operator_crd)
    cert_manager_crds = [doc for doc in documents(cert_manager_crd_file) if doc["kind"] == "CustomResourceDefinition"]
    kubernetes_openapi = json.loads(Path(kubernetes_schema).read_text(encoding="utf-8"))
    crds = validate_components(release_dir, version, cert_manager_crds, kubernetes_openapi)
    workload = documents(cluster_yaml)
    infrastructure = [obj for obj in workload if obj["apiVersion"].split("/")[0] == GROUP]
    require({obj["kind"] for obj in infrastructure} == {"ProxmoxLxcCluster", "ProxmoxLxcMachineTemplate"}, "Template must use CAPLXC infrastructure kinds")
    for obj in infrastructure:
        validate_object(obj, crds)
    targets = {(obj["kind"], obj["metadata"]["name"]) for obj in infrastructure}
    for kind, path in (
        ("Cluster", ("infrastructureRef",)),
        ("KubeadmControlPlane", ("machineTemplate", "spec", "infrastructureRef")),
        ("MachineDeployment", ("template", "spec", "infrastructureRef")),
    ):
        obj, = [obj for obj in workload if obj["kind"] == kind]
        ref = obj["spec"]
        for field in path:
            ref = ref[field]
        require(ref["apiGroup"] == GROUP and (ref["kind"], ref["name"]) in targets, f"Wrong infrastructure reference on {kind}")
    print(f"Validated {version} release manifests, operator example and rendered workload template")


if __name__ == "__main__":
    try:
        version, release_dir, operator_crd, cert_manager_crd_file, kubernetes_schema, cluster_yaml = sys.argv[1:]
        validate_release(version, Path(release_dir), operator_crd, cert_manager_crd_file, kubernetes_schema, cluster_yaml)
    except (ValueError, KeyError, jsonschema.ValidationError, yaml.YAMLError) as error:
        sys.exit(str(error))
