#!/usr/bin/env bash
# Publish a signed GHCR index and a complete GitHub Release from already-built assets.
set -euo pipefail

tag_digest() {
    local tag=$1 token headers status digest
    token=$(curl --fail --silent --show-error --user "$GITHUB_ACTOR:$GH_TOKEN" \
        --get --data-urlencode "service=ghcr.io" \
        --data-urlencode "scope=repository:${IMAGE#ghcr.io/}:pull" https://ghcr.io/token | jq -er .token)
    printf '::add-mask::%s\n' "$token" >&2
    headers=$(mktemp)
    status=$(curl --silent --show-error --head --dump-header "$headers" --output /dev/null \
        --write-out '%{http_code}' --header "Authorization: Bearer $token" \
        --header 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
        "https://ghcr.io/v2/${IMAGE#ghcr.io/}/manifests/$tag")
    digest=$(awk 'tolower($1) == "docker-content-digest:" {gsub(/\r/, "", $2); print $2}' "$headers")
    rm -f "$headers"
    case "$status" in
        200) [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] && printf '%s\n' "$digest" ;;
        404) return 0 ;;
        *) printf 'Could not read GHCR tag %s (HTTP %s)\n' "$tag" "$status" >&2; return 1 ;;
    esac
}

verify_signature() {
    cosign verify \
        --certificate-identity "https://github.com/$GITHUB_REPOSITORY/.github/workflows/release.yaml@refs/tags/$VERSION" \
        --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
        "$IMAGE@$1" >/dev/null
}

resolve_image() {
    local digest existing=false image_index arch
    digest=$(tag_digest "$VERSION")
    if [[ -n "$digest" ]]; then
        verify_signature "$digest"
        existing=true
    else
        digest=$BUILT_DIGEST
    fi
    [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]
    image_index=$(docker buildx imagetools inspect --raw "$IMAGE@$digest")
    {
        printf 'digest=%s\nexisting=%s\n' "$digest" "$existing"
        for arch in amd64 arm64; do
            printf '%s=' "$arch"
            jq -er --arg arch "$arch" \
                '[.manifests[] | select(.platform.os == "linux" and .platform.architecture == $arch) | .digest] | select(length == 1) | .[0] | select(test("^sha256:[0-9a-f]{64}$"))' \
                <<< "$image_index"
        done
    } >> "$GITHUB_OUTPUT"
}

publish_release() {
    local current releases draft latest release_flag=--latest=false
    local prerelease_flag=()
    verify_signature "$DIGEST"

    # Determine state from a successful GitHub response so transient errors are fatal.
    releases=$(gh api --paginate --slurp "repos/$GITHUB_REPOSITORY/releases")
    draft=$(jq -r --arg version "$VERSION" '.[][] | select(.tag_name == $version) | .draft' <<< "$releases")
    if [[ "$VERSION" == *-* ]]; then
        prerelease_flag=(--prerelease)
    else
        latest=$(jq -r '.[][] | select(.draft == false and .prerelease == false) | .tag_name | select(test("^v[0-9]+\\.[0-9]+\\.[0-9]+$"))' <<< "$releases")
        latest=$(printf '%s\n%s\n' "$latest" "$VERSION" | sort -V | tail -n 1)
        if [[ "$latest" == "$VERSION" ]]; then
            release_flag=--latest
        fi
    fi

    if [[ -z "$draft" ]]; then
        gh release create "$VERSION" --verify-tag --draft --generate-notes --title "$VERSION" \
            "${prerelease_flag[@]}" out/*
    elif [[ "$draft" == true ]]; then
        gh release upload "$VERSION" out/* --clobber
    fi

    current=$(tag_digest "$VERSION")
    if [[ -n "$current" && "$current" != "$DIGEST" ]]; then
        printf 'Refusing to overwrite %s:%s (%s)\n' "$IMAGE" "$VERSION" "$current" >&2
        return 1
    fi
    if [[ -z "$current" ]]; then
        docker buildx imagetools create --tag "$IMAGE:$VERSION" "$IMAGE@$DIGEST"
    fi
    [[ "$(tag_digest "$VERSION")" == "$DIGEST" ]]

    if [[ "$draft" != false ]]; then
        gh release edit "$VERSION" --draft=false "$release_flag"
    fi
    if [[ "$release_flag" == --latest ]]; then
        docker buildx imagetools create --tag "$IMAGE:latest" "$IMAGE@$DIGEST"
        [[ "$(tag_digest latest)" == "$DIGEST" ]]
    fi
}

case "$1" in
    resolve) resolve_image ;;
    publish) publish_release ;;
    *) exit 2 ;;
esac
