Describe 'verify-versions.sh'
  setup() { setup_fixture_repo; setup_go_mock; setup_docker_mock; return; }
  cleanup() { cleanup_docker_mock; cleanup_go_mock; cleanup_fixture_repo; return; }
  BeforeEach 'setup'
  AfterEach 'cleanup'

  Include '../helpers.sh'

  It 'passes with consistent fixtures'
    When run script ../verify-versions.sh
    The status should be success
  End

  It 'detects Go version mismatch in Dockerfile'
    dockerfile_set_go '1.24.0' 'abcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcd' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'Go version mismatch'
  End

  It 'passes with dynamic ENVTEST_K8S_VERSION derived from k8s.io/api'
    When run script ../verify-versions.sh
    The status should be success
  End

  It 'detects cluster-api require/replace mismatch'
    gomod_set_require 'v1.11.0' 'sigs.k8s.io/cluster-api' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'cluster-api version mismatch'
  End

  It 'detects KUBERNETES_VERSION mismatch in e2e config'
    e2econfig_set_k8s 'v1.30.0' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'KUBERNETES_VERSION mismatch'
  End

  It 'detects --kubernetes-version mismatch in docs'
    docs_set_k8s 'v1.30.0' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'docs --kubernetes-version mismatch'
  End

  It 'detects cluster-api version mismatch in e2e config'
    e2econfig_set_capi 'v1.9.0' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'cluster-api version mismatch'
    The error should include 'e2e config'
  End

  It 'detects capmox major.minor not listed in metadata.yaml'
    clusterctl_set_version 'v0.99.0' >/dev/null
    e2econfig_set_capmox 'v0.99.99' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'v0.99 is not listed in metadata.yaml'
  End

  It 'detects capmox e2e sentinel mismatch'
    e2econfig_set_capmox 'v0.7.99' >/dev/null
    When run script ../verify-versions.sh
    The status should be failure
    The error should include 'capmox e2e sentinel mismatch'
  End

  It 'accepts a pre-release clusterctl version whose core is in metadata'
    clusterctl_set_version 'v0.8.2-rc.0' >/dev/null
    When run script ../verify-versions.sh
    The status should be success
  End
End
