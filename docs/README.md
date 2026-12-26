# Documentation

The reference documentation for gohai. The programs that you can run are in
[`examples/`](../examples). The contributor setup and the conventions are in
[CONTRIBUTING.md](../CONTRIBUTING.md).

| Document                                       | Covers                                                                                                 |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| [reference/README.md](reference/README.md)     | Each command of the CLI and each spec, as the binary writes them                                       |
| [collectors/README.md](collectors/README.md)   | Each collector, its category, its default state and its backing library, one page for each             |
| [methodology.md](methodology.md)               | The library that each collector wraps, and what the page of a collector must contain                   |
| [adding-a-collector.md](adding-a-collector.md) | The steps to write a new collector                                                                     |
| [extensions.md](extensions.md)                 | How a program outside gohai writes a collector of its own, tests it, and checks its spec and its facts |
| [ocsf-validation.md](ocsf-validation.md)       | How to validate the gohai output and the vendor extension against the upstream OCSF schema             |

The field names and the OCSF gap analysis are in
[`schemas/`](../schemas/README.md). The JSON Schema is
[`pkg/gohai/validate/gohai.schema.json`](../pkg/gohai/validate/gohai.schema.json).
