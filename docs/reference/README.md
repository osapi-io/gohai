# The gohai command line

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Each page tells one command of gohai, or one spec, as the binary tells it. `gohai help <command> --json` gives the same as data.

## Commands

- [gohai](gohai.md): Collect system facts.
- [gohai collect](gohai_collect.md): Collect system facts.
- [gohai collector](gohai_collector.md): List, describe and validate the collectors this binary has.
- [gohai collector get](gohai_collector_get.md): Show a collector: its constructor, its fields, and what it reads on each platform.
- [gohai collector list](gohai_collector_list.md): List the collectors: category, whether it runs by default, dependencies.
- [gohai collector spec](gohai_collector_spec.md): Print the parts of a collector.
- [gohai collector spec get](gohai_collector_spec_get.md): Print each part of a collector, what it does and when to use it.
- [gohai collector validate](gohai_collector_validate.md): Check every collector against the rules, and print the fix of each problem.
- [gohai extension](gohai_extension.md): List, describe, validate and start the extensions this binary has.
- [gohai extension create](gohai_extension_create.md): Write an extension module: the extension, its test, and what an agent needs to work on it.
- [gohai extension get](gohai_extension_get.md): Show an extension: its fact type, its fields, and what it reads on each platform.
- [gohai extension list](gohai_extension_list.md): List the extensions: kind, module and module version.
- [gohai extension spec](gohai_extension_spec.md): Print the parts of an extension.
- [gohai extension spec get](gohai_extension_spec_get.md): Print each part of an extension, what it does and when to use it.
- [gohai extension validate](gohai_extension_validate.md): Check every extension, and each schema file, against the rules, and print the fix of each problem.
- [gohai skill](gohai_skill.md): Show and install the agent skills that this binary has.
- [gohai skill get](gohai_skill_get.md): Print a skill, or one of its reference files.
- [gohai skill install](gohai_skill_install.md): Install the skills of this binary into a repository.
- [gohai skill list](gohai_skill_list.md): List the skills that this binary has.
- [gohai validate](gohai_validate.md): Validate JSON against the gohai schema.
- [gohai version](gohai_version.md): Display the version of gohai, and the extensions that it has.
- [gohai xbuild](gohai_xbuild.md): Build a gohai binary with extensions compiled in.

## Specs

- [The parts of a collector](spec-collector.md): from `gohai collector spec get`.
- [The parts of an extension](spec-extension.md): from `gohai extension spec get`.
