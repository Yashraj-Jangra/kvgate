# Local catalog

```sh
kvgate catalog search embedding
kvgate catalog info aws-g5.xlarge
kvgate catalog info --format json kimi-k2
kvgate catalog snapshot
```

The snapshot joins the planner presets and the [model matrix](compatibility.md) with source links, fixture names, upstream license labels and review dates. A model revision is the SHA-256 of the selected config fields after JSON normalization. Device revisions track catalog edits. Dates describe the catalog review. Capacities use nominal planning GiB (1 GiB = 1024^3 bytes). Confirm usable memory with the actual runtime. License labels describe upstream model cards, and the supplied fixtures contain no weights.

The [Mac mini M4](https://support.apple.com/en-us/121555) preset shares its nominal 32 GiB with the OS. Reserve system use explicitly. The [AWS G5](https://aws.amazon.com/ec2/instance-types/g5/) preset represents one A10G on g5.xlarge. Supply a local price to compare costs. For custom hardware set `vram_gb` per device. An estimate cannot establish runtime precision support, model quality or throughput.
