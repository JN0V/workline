---
sources:
  - defaults/ci/gitlab/workline.gitlab-ci.yml#variables.WORKLINE_IMAGE
  - defaults/ci/gitlab/workline.gitlab-ci.yml#variables.WORKLINE_RUNS_DIR
  - defaults/ci/gitlab/workline.gitlab-ci.yml#.workline
  - defaults/ci/gitlab/workline.gitlab-ci.yml#.workline:trust
  - defaults/ci/gitlab/workline.gitlab-ci.yml#.workline:environment
  - defaults/ci/gitlab/workline.gitlab-ci.yml#.workline:claude
  - defaults/ci/gitlab/workline.gitlab-ci.yml#.workline:ready
  - defaults/ci/gitlab/workline.gitlab-ci.yml#workline:propose
  - internal/forge/gitlab.go#gitlab.connect
  - internal/forge/gitlab_merge.go#gitlab.AutoMerge
  - internal/runner/agent/claude.go#shellTools
  - Dockerfile
checked: 3f432ab14
judged: c9d96e2
verified: agent:claude-code
judged-in-parts: e8a46f7
---
# workline on a self-managed GitLab

As on [gitlab.com](ci-gitlab.md#gitlabcom), with what an instance of your
own changes. **Not tried yet on one**: tell us what differs.

- **The image**: jobs run in `ghcr.io/jn0v/workline:<version>`. Runners
  that cannot reach ghcr.io pull it from your registry: copy it there
  (`docker pull`, `docker tag`, `docker push`) and set `WORKLINE_IMAGE` to
  its name, without the tag. The runners need the Docker executor.
- **Your certificate authority**: the jobs add `CI_SERVER_TLS_CA_FILE`,
  which the runner gives when the instance uses its own, to the image's
  trusted ones: git and workline then accept the instance.
- **The address**: workline talks to the API of the instance the job runs
  on (`CI_API_V4_URL`); nothing to set, nothing to install.
- **The agent** reaches out — Claude Code, for one, needs npm's registry
  and Anthropic's API. Without that, set no `CLAUDE_CODE_OAUTH_TOKEN`: the
  jobs run with no agent.
- **The developer's agent runs commands** in a sandbox the image holds
  (bubblewrap). A Docker runner's default profile refuses it: the
  developer then says so, and does not ask the agent. Give its jobs a
  runner with `privileged = true`, as gitlab.com's are
  ([its runner](gitlab/tester-developer.md#the-developer)).
- **Tokens**: project access tokens exist on every tier of a self-managed
  instance. Scope them to the environment `workline`, as on gitlab.com
  ([how](gitlab/environment.md)); the try is in
  [#520](https://github.com/JN0V/workline/issues/520).
- **The reviewer when a merge request becomes ready**: before GitLab
  17.10, no `CI_MERGE_REQUEST_DRAFT`, so the merge request is read from
  the API, before the agent is installed, none on a draft; a job token
  that reads no notes leaves one lens, said in the
  log, unless the job has `GITLAB_TOKEN`
  ([how](../roles/reviewer/docs/ready.md)).
- **One pipeline per merge request at a time**: the same project setting
  as on gitlab.com, **Auto-cancel redundant pipelines**
  ([how](ci-gitlab.md#6-one-pipeline-per-merge-request)).
- **The [merge policy](engine/merge-policy.md)**: a merge request is set to merge
  when its pipeline succeeds by the merge API, both its names sent —
  `auto_merge`, and the older `merge_when_pipeline_succeeds` an instance
  from before it reads.
