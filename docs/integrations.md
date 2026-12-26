# Gate several deployments in CI

Use kvgate 0.8 or newer. From the repository root, record two budgets on a trusted revision. Save the snapshot alongside the revision and the CLI version.

```sh
kvgate gate --targets examples/targets.json --policy examples/policy.json \
  --snapshot previous.json --format markdown
```

After changing a model, workload or hardware setting, compare against the saved peaks.

```sh
kvgate gate --targets examples/targets.json --policy examples/policy.json \
  --baseline previous.json --snapshot candidate.json --format sarif > budgets.sarif
```

Exit 0 means every target passed. Exit 1 means a budget or threshold failed. Exit 2 indicates an input or execution error. A snapshot can be written on a failed gate. Promote only reviewed passing snapshots. Use a fresh output path for each run because existing files are protected.

## Files and limits

- The [manifest](../examples/targets.json) names 1–32 targets. Resolve YAML paths relative to the manifest directory. Avoid absolute paths and traversal. Use stable, unique names up to 64 characters, starting with a letter or digit followed by letters, digits, dots, underscores or hyphens.
- The [policy](../examples/policy.json) can require target names and constrain `max_vram_pct`, `max_prompt_tokens`, `min_concurrency` and `max_vram_delta_pct`. The stricter of the organization and local limits wins. A required name alone cannot ensure that the correct model was tested. Source the workflow, manifest, policy and baseline from a trusted revision for enforcement.
- Each JSON input is limited to 1 MiB. A schema 1 snapshot stores `peaks_gib` by name. Every current name needs a positive historical peak. Growth is `100 × (current − previous) / previous`. A policy growth limit requires a baseline. A YAML growth limit applies when comparing with a baseline. Violations use `KVG006`. Retain successive snapshots in your CI artifact store to track longer trends.

## GitHub Actions

This example runs from a checkout containing the sample files. Pin the action to a reviewed commit in production. Supply `baseline` when the previous trusted artifact has been downloaded.

```yaml
permissions:
  contents: read
jobs:
  budgets:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6
      - id: budgets
        uses: Yashraj-Jangra/kvgate@main
        with:
          mode: gate
          targets: examples/targets.json
          policy: examples/policy.json
          format: markdown
      - uses: actions/upload-artifact@v7
        if: always() && steps.budgets.outputs.snapshot-file != ''
        with:
          name: peaks
          path: ${{ steps.budgets.outputs.snapshot-file }}
```

The action exposes `status`, `exit-code`, `summary-file` and, in gate mode, `snapshot-file`. Optional integrations need additional access.

| Input | Setup |
| --- | --- |
| `comment: "true"` | On a trusted PR grant `pull-requests: write`. The action finds the marked [bot comment](https://docs.github.com/en/rest/issues/comments) and updates the status and run link. Serialize runs per PR to avoid concurrent first posts. |
| `format: sarif` with `upload-sarif: "true"` | Enable code scanning and grant `security-events: write`. The upload runs on pass or budget failure. |
| `slack-webhook: ${{ secrets.SLACK_WEBHOOK }}` | Use a [Slack incoming webhook](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/) on trusted jobs. Slack receives status, repository and run link. |

Keep read-only permissions on fork runs. Leave write integrations and secrets disabled for untrusted changes. Config files reference local paths. Use isolated runners without unrelated private data and review reports before sharing them.

## GitLab and Jenkins

Copy the [GitLab job](../examples/ci/gitlab-ci.yml) or [Jenkins pipeline](../examples/ci/Jenkinsfile) into a consumer repository. Install a [verified CLI](distribution.md) on the `kvgate` runner or agent PATH. Both examples archive SARIF and a per-build snapshot, including on budget failures. Adjust the sample paths for your checkout.
