# Local catalog

## Optional authenticated update

Only `catalog update` makes a network request. Set `KVGATE_CATALOG_TOKEN` through your secret manager for the trusted publisher. Pass that publisher's HTTPS URL and independently verified SHA-256 of the downloaded JSON. The URL must have no credentials, query or fragment. The client sends a bearer token to that host, refuses redirects and limits responses to 4 MiB. Never use a token intended for a different service.

```sh
kvgate catalog update --url "$CATALOG_URL" --sha256 "$EXPECTED_SHA256" --output reviewed.json
kvgate catalog search --file reviewed.json embedding
```

A publisher can serve the JSON from `catalog snapshot`. Use a new file per revision. Review it with search or info. Downloaded metadata never changes built-in plans, runs code or loads external model files.

## Offline commands

```sh
kvgate catalog search embedding
kvgate catalog info aws-g5.xlarge
kvgate catalog info --format json kimi-k2
kvgate catalog snapshot
```

The snapshot joins the planner presets and the [model matrix](compatibility.md) with source links, fixture names, upstream license labels and review dates. A model revision is the SHA-256 of the selected config fields after JSON normalization. Device revisions track catalog edits. Dates describe the catalog review. Capacities use nominal planning GiB (1 GiB = 1024^3 bytes). Confirm usable memory with the actual runtime. License labels describe upstream model cards, and the supplied fixtures contain no weights.

The [Mac mini M4](https://support.apple.com/en-us/121555) preset shares its nominal 32 GiB with the OS. Reserve system use explicitly. The [AWS G5](https://aws.amazon.com/ec2/instance-types/g5/) preset represents one A10G on g5.xlarge. Supply a local price to compare costs. For custom hardware set `vram_gb` per device. An estimate cannot establish runtime precision support, model quality or throughput.
