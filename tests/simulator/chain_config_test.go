package simulator

// chainConfig is DomoticsCore's line, the target of V1: its
// .workline/config.yaml copied whole at 03205a6590a9 (JN0V/DomoticsCore),
// comments cut, plus one gate on its pull requests, which DomoticsCore
// has not yet: a static check, here g++'s syntax check of every
// component's public headers (an _impl.h is read through its own); and
// the product owner's level, normal, the role's default it ran at then
// (cautious since #3024).
//
// The chain the pairs cut from: an issue through the product owner, the
// spec reviewer, the tester and the developer; its pull request through
// the committer, the documentalist, the gate, the tester and the
// reviewer.
const chainConfig = `roles:
  committer:
    settings:
      internal-codes-allow: [UTF-8, UTF-16, UTF8, UTF16, SHA-1, SHA-256, SHA-512, SHA1, SHA256, SHA512, ISO-8601, 'RFC-[0-9]+', 'CVE-[0-9]+',
        'IPv[46]', x86, x64, arm64, amd64, win32, win64, 'H26[45]', 'MP[34]', 'HTTP[23]', OAuth2, 'ES20[0-9]{2}', 'v[0-9]+', 'Go1[0-9]+',
        'ESP32', 'ESP8266']
  documentalist:
    settings:
      max-open-merge-requests: 3
      ai-max-calls: 5
      parts-max-per-run: 8
      ai-max-tokens: 400000
      sample: {judge: "claude:opus", after: ab2876ae9f5c20fa1128aae15e16f36c1bc3d118}
  product-owner:
    settings:
      autonomy: normal
      acts: {split: {mode: act}, effort: {mode: act}}
  tester:
    settings:
      test-command: tools/workline-tests.sh {report}
      code-lines-max: 1000
      test-paths: ["DomoticsCore-*/test/**", "DomoticsCore-WebUI/webui_test/**"]
      build-errors:
        - error: '^(?P<file>[^\s:]+\.(?:cpp|cc|c|h|hpp)):\d+:\d+: error: (?P<message>.+)$'
          missing-name:
            - "^[‘'][\\w:]+[’'] was not declared in this scope"
            - "^[‘'][\\w:]+[’'] has not been declared"
            - "^[‘'][\\w:]+[’'] is not a member of [‘'][\\w:]+[’']"
            - "^[‘'](?:const )?(?:class|struct) [^’']+[’'] has no member named [‘']\\w+[’']"
          test-name: '(?m)^(?:static\s+)?void\s+(test_\w+)\s*\(\s*(?:void)?\s*\)'
  developer:
    settings:
      proof-command: tools/workline-tests.sh {report} {packages}
  reviewer:
    settings:
      ai-findings: {verifier: block}
      code-lines-max: 3000
      ai-max-tokens: 600000

routing:
  events: {pre-push: [committer, documentalist], merge-request: [committer, documentalist, "gate:static", tester, reviewer],
    schedule: [documentalist, product-owner, reviewer], issue: [product-owner, reviewer, tester, developer]}
  wip: {ready: 10}
  reconcile-max: 10

gates:
  static:
    checks:
      - id: syntax
        run: for h in DomoticsCore-*/include/DomoticsCore/*.h; do case $h in *_impl.h) continue;; esac; g++ -std=c++17 -fsyntax-only -w $(printf ' -I%s' DomoticsCore-*/include) "$h" || exit 1; done
        output: exit

merge: {autonomy: cautious}
`
