Newer releases are on [GitHub](https://github.com/bart-sysf/timekeepr/releases). This file ends at version 1.14.1.

## [1.14.1](https://github.com/bart-sysf/timekeepr/compare/v1.14.0...v1.14.1) (2026-12-28)


### Bug Fixes

* document the login, token and report limits ([8a4a363](https://github.com/bart-sysf/timekeepr/commit/8a4a363a7d1ce5aec5ef5ef9d442d26bbf6f6be4))
* hold login limits per address and name and count IPv6 by network ([a23b084](https://github.com/bart-sysf/timekeepr/commit/a23b08418f8ff2a31dbbe64d0afd26d8674c5cab))
* keep the proxy note with the token limits ([259ded6](https://github.com/bart-sysf/timekeepr/commit/259ded62afd5585464b8fbb4cfa59c2a33059c05))
* remove remembered week rows at logout ([df3e370](https://github.com/bart-sysf/timekeepr/commit/df3e3708bb3a74d66a528f634fed987aab20c931))
* run at most two exports or reports at the same time ([575b6e6](https://github.com/bart-sysf/timekeepr/commit/575b6e6e283541bd43498ad6627814c85d99837e))
* take one MCP message per request and bound token requests ([335a804](https://github.com/bart-sysf/timekeepr/commit/335a8049b1d742416a3e9e52d84c58c562d8a2b1))
* warn at the start when an https origin has no trusted proxies ([e4f2476](https://github.com/bart-sysf/timekeepr/commit/e4f2476b002958de8e07b01e6f793aa8ae7e10dd))

# [1.14.0](https://github.com/bart-sysf/timekeepr/compare/v1.13.1...v1.14.0) (2026-12-11)


### Features

* group projects by customer, search the catalog and add entries from a week cell ([02fb049](https://github.com/bart-sysf/timekeepr/commit/02fb049db44b6864c89cdaa91a5030d1a6ebfc91))

## [1.13.1](https://github.com/bart-sysf/timekeepr/compare/v1.13.0...v1.13.1) (2026-12-11)

# [1.13.0](https://github.com/bart-sysf/timekeepr/compare/v1.12.1...v1.13.0) (2026-12-11)


### Bug Fixes

* keep tablet widths from scrolling sideways and tidy row actions ([c02b45e](https://github.com/bart-sysf/timekeepr/commit/c02b45e05d40837af0c668a3af1b8d1150c1f1cf))
* let record table actions wrap on narrow screens ([57d9fb6](https://github.com/bart-sysf/timekeepr/commit/57d9fb6a31883220424a18bfcae15ef68d8b1e99))
* skip the pre-upgrade backup for a database that never started ([17e0270](https://github.com/bart-sysf/timekeepr/commit/17e02703b48fcd8809774fc5b416e9d5aea1b898))


### Features

* rate limit API token requests over REST and MCP ([07e9eba](https://github.com/bart-sysf/timekeepr/commit/07e9ebaa0900514f7b3a73a9f2e25d95e5f244a1))

## [1.12.1](https://github.com/bart-sysf/timekeepr/compare/v1.12.0...v1.12.1) (2026-12-11)

# [1.12.0](https://github.com/bart-sysf/timekeepr/compare/v1.11.1...v1.12.0) (2026-12-11)


### Bug Fixes

* build with Go 1.27.5 for the standard library security fixes ([612ad0a](https://github.com/bart-sysf/timekeepr/commit/612ad0aad0621a8176762bc0d2d96711babf80d4))
* keep rows, focus and dates consistent on the Reports screen ([1d3a546](https://github.com/bart-sysf/timekeepr/commit/1d3a546d238593b845c3df110493ca7bf80df7d5))
* steady the report header and line up the filters and overview ([d1b265f](https://github.com/bart-sysf/timekeepr/commit/d1b265f29fafac49afbddf5e4c6d133799531379))


### Features

* add a deployment compose file for private servers ([bc8e726](https://github.com/bart-sysf/timekeepr/commit/bc8e7264d665b544bc48126f7c81d0c9c654fbc0))
* add report queries, periods and formats ([aecb8be](https://github.com/bart-sysf/timekeepr/commit/aecb8be93fc5b2e72f64d74c3657b5238754fb9e))
* add Reports to the navigation and filter former members ([d70008b](https://github.com/bart-sysf/timekeepr/commit/d70008b573cb64e02628a2a1beeadd4bb32306c1))
* add the Reports screen with totals, trip log and targets ([0784b7d](https://github.com/bart-sysf/timekeepr/commit/0784b7d7f4ad7a16ccff4e12589b879c2a521803))
* back up the database before a schema upgrade ([cc6f9b4](https://github.com/bart-sysf/timekeepr/commit/cc6f9b4ce8e3800032819be778b053b5667da9ee))
* replace the Overview placeholder with my work, target and billing ([8bfd781](https://github.com/bart-sysf/timekeepr/commit/8bfd781c61e9a8243281212b328b3321374e7f9b))

## [1.11.1](https://github.com/bart-sysf/timekeepr/compare/v1.11.0...v1.11.1) (2026-12-10)


### Bug Fixes

* check every required entry field before saving ([c057a36](https://github.com/bart-sysf/timekeepr/commit/c057a366ff212e3fbc7fcb86049ad1af3a8a4518))
* compact phone entry cards, keep Save in reach and stop project detail scrolling sideways ([d5560d6](https://github.com/bart-sysf/timekeepr/commit/d5560d6e92fef3033989f5457fa854cc965ba351))
* give the toast dismiss button a hover state ([2eea7e0](https://github.com/bart-sysf/timekeepr/commit/2eea7e0a0204f1408236541ac5edb55eb71e48d2))
* keep the Clear filters layout and trim entry text as the server does ([55d1b59](https://github.com/bart-sysf/timekeepr/commit/55d1b59c03941da0abf40e2a592a75d1b76fe4c8))
* mark optional entry fields and focus the first problem after a refused save ([6129fb5](https://github.com/bart-sysf/timekeepr/commit/6129fb5de36f4153c316ff10ac3967da05dc925b))
* restore week grid deletions with Ctrl+Z ([dcba90f](https://github.com/bart-sysf/timekeepr/commit/dcba90f7faba0639edf3152e1b66f3cd456495a6))
* stack toasts, pause them while in use and let them be dismissed ([c161763](https://github.com/bart-sysf/timekeepr/commit/c16176387ec1a72c165194ee135c1e321d32598f))

# [1.11.0](https://github.com/bart-sysf/timekeepr/compare/v1.10.0...v1.11.0) (2026-12-10)


### Features

* breakdown, trip log, CSV export and annual hours target routes ([cc00ab2](https://github.com/bart-sysf/timekeepr/commit/cc00ab265e5f0526e4c64b06ec7d7420b4f9a947))
* describe the reports API and annual targets in the docs ([215df5c](https://github.com/bart-sysf/timekeepr/commit/215df5cc658b0187d39243a1fbf84e04039447f7))
* document the report and annual target routes in OpenAPI ([a7fa72e](https://github.com/bart-sysf/timekeepr/commit/a7fa72ecf988b4ab6a0f63d3cde9eb58df5e6149))
* report breakdown, trip log and annual hours target services ([925a160](https://github.com/bart-sysf/timekeepr/commit/925a1604ad4acd568874a23dbbd071c03dd67633))
* state the utilization formula and its no-data case ([60d47e6](https://github.com/bart-sysf/timekeepr/commit/60d47e62973969c51ca76362144b02707e7d5e3f))

# [1.10.0](https://github.com/bart-sysf/timekeepr/compare/v1.9.0...v1.10.0) (2026-12-10)


### Bug Fixes

* keep billing failures and actions visible ([c00a04e](https://github.com/bart-sysf/timekeepr/commit/c00a04e5e3816b28ab51763e5ae9c1cd4d5d4613))


### Features

* add the billing filters and selection model ([f4f217d](https://github.com/bart-sysf/timekeepr/commit/f4f217d97e32181bb5f36366b76ca482a5a7fa80))
* add the Billing page ([8cfe65b](https://github.com/bart-sysf/timekeepr/commit/8cfe65b01976a7aa61068aeb19c695d9075ca5ca))
* put Billing and Settings in the nav, with a More menu on phones ([296e611](https://github.com/bart-sysf/timekeepr/commit/296e611dbf05f1b3ca68ee7ab89e2389387a241d))

# [1.9.0](https://github.com/bart-sysf/timekeepr/compare/v1.8.0...v1.9.0) (2026-12-10)


### Features

* add billing totals, selection, process and reopen services ([81253ae](https://github.com/bart-sysf/timekeepr/commit/81253aea8f0ba8a569e2c7706f6ebfec2fc73083))
* add the billing API ([185bde9](https://github.com/bart-sysf/timekeepr/commit/185bde913a5cf4a9f66ab735a750ccb759f17bf8))
* label processed and reopened history items ([f10be1a](https://github.com/bart-sysf/timekeepr/commit/f10be1aa7d0b2cb6794d5508d75837807b4a495f))

# [1.8.0](https://github.com/bart-sysf/timekeepr/compare/v1.7.0...v1.8.0) (2026-12-10)


### Features

* add summary and outstanding work services ([5c5bb93](https://github.com/bart-sysf/timekeepr/commit/5c5bb93a132b790357cc17268d2425aff90821b3))
* add the MCP server and its tools ([df4fef5](https://github.com/bart-sysf/timekeepr/commit/df4fef53c656a04536e081fc295f62401ebd6f5c))
* serve MCP at /mcp ([f0e8a4b](https://github.com/bart-sysf/timekeepr/commit/f0e8a4bbf484e101e8846ccd21ee72821108840f))
* serve summary and outstanding work over REST ([0fa797a](https://github.com/bart-sysf/timekeepr/commit/0fa797adfc54098b1bc818eb6da54754673e2ede))

# [1.7.0](https://github.com/bart-sysf/timekeepr/compare/v1.6.0...v1.7.0) (2026-12-10)


### Features

* add the API token service ([f78cb16](https://github.com/bart-sysf/timekeepr/commit/f78cb1647b7309548883ea7e6c0619252368e1ab))
* add the API token table and purge tokens with their organization ([2bba0f4](https://github.com/bart-sysf/timekeepr/commit/2bba0f4ebc77f5bc35bc51cb351764d996ad02f1))
* authenticate API tokens on the REST API ([14a8ef6](https://github.com/bart-sysf/timekeepr/commit/14a8ef65794b36a851b7e771fe68b1821e912b60))
* document API tokens ([b4d6032](https://github.com/bart-sysf/timekeepr/commit/b4d60323058c5d88bbf1fbfd1c778a50e6045288))
* document that tokens cannot read preferences ([cfe5b35](https://github.com/bart-sysf/timekeepr/commit/cfe5b35b352142239a0ea47f8edcdd67cd75caab))
* keep the token table aligned and within narrow screens ([fd3a2d1](https://github.com/bart-sysf/timekeepr/commit/fd3a2d1d509705ab9761b8cec63ff257a846fd1b))
* limit token reads and writes to what the preset allows ([7bbecff](https://github.com/bart-sysf/timekeepr/commit/7bbecffd93605baca8ea1f8a894b9d119f2bbe20))
* manage API tokens in organization settings ([1a7f921](https://github.com/bart-sysf/timekeepr/commit/1a7f9216b318b645abc9c1976971ab168adc0c16))
* revoke API tokens with the account, membership and restore ([80e754d](https://github.com/bart-sysf/timekeepr/commit/80e754dd7754decae1ee0ec8a9b67a61a349e8f2))

# [1.6.0](https://github.com/bart-sysf/timekeepr/compare/v1.5.0...v1.6.0) (2026-12-10)


### Bug Fixes

* keep pending week saves visible and on the week shown ([64cd7ec](https://github.com/bart-sysf/timekeepr/commit/64cd7ec14caeca2b70e4212a3d54fe82d1e4c80d))


### Features

* add the week screen with a keyboard grid and a day view ([8c09e87](https://github.com/bart-sysf/timekeepr/commit/8c09e87207c74b7d57cc3c9781513747634d3781))
* add the week screen's rows, cell actions and remembered rows ([dd867cc](https://github.com/bart-sysf/timekeepr/commit/dd867ccbcf848dc0b7adba8582a17f87cce7f105))
* document the week view and keep its prompt on screen ([13e98c4](https://github.com/bart-sysf/timekeepr/commit/13e98c40466c35f30d62a982c7417169072ef3e8))
* group one member's week into rows, cells and totals ([062076f](https://github.com/bart-sysf/timekeepr/commit/062076fea3d90c8939eac5504fed19f3df94412a))
* serve a member's week at GET /organizations/{orgId}/week ([4c4de66](https://github.com/bart-sysf/timekeepr/commit/4c4de66c76e9bc614a0a47a403ac53bdec4fd9aa))

# [1.5.0](https://github.com/bart-sysf/timekeepr/compare/v1.4.0...v1.5.0) (2026-12-10)


### Bug Fixes

* stop a restore while another command has the database open ([2a83895](https://github.com/bart-sysf/timekeepr/commit/2a83895c133ab1a9b0d1ef2e11518768412ef657))


### Features

* add a backups volume and smoke-test backup create ([fb34bac](https://github.com/bart-sysf/timekeepr/commit/fb34bac42358b0d5666f12f52dd65749519d7c52))
* add backup create, backup restore and org delete commands ([ec7a4fb](https://github.com/bart-sysf/timekeepr/commit/ec7a4fbb8331482f429f32b7c913c05960cf93d3))
* add migration, raw transaction and audit action support for backups ([1b78b9b](https://github.com/bart-sysf/timekeepr/commit/1b78b9bbd1d44816170cb6e15598c22af0ac1f79))
* add verified online backups and restore ([5b584bb](https://github.com/bart-sysf/timekeepr/commit/5b584bb330ace923fd0a360306c5d4701f401b4c))
* delete an archived organization after a verified backup ([7d46034](https://github.com/bart-sysf/timekeepr/commit/7d4603497dab6ef0773d35a6f214692694ba81d0))
* document backup, restore and organization deletion ([0183605](https://github.com/bart-sysf/timekeepr/commit/0183605475b7ccabdd9647facd1ebfb03a8fd35c))

# [1.4.0](https://github.com/bart-sysf/timekeepr/compare/v1.3.0...v1.4.0) (2026-12-10)


### Bug Fixes

* center dialogs, fit four nav links on phones and polish the Entries layout ([04295e7](https://github.com/bart-sysf/timekeepr/commit/04295e7b24e107c0a885f04989e6e2c81ac72d02))
* never hide a person error or keep a stale list error ([fa0bbd5](https://github.com/bart-sysf/timekeepr/commit/fa0bbd52cf46098e311c4712b9661c4aa254d373))


### Features

* add the Entries screen with quick entry, filters, editing and history ([8acf6ae](https://github.com/bart-sysf/timekeepr/commit/8acf6aea0bc3088fb747ff6a0efa32124e350d2f))
* add the entry API calls, last-entry memory, toasts and strings ([09489aa](https://github.com/bart-sysf/timekeepr/commit/09489aa3d40cae2ddc53bf382d83f8d0ba5030de))
* read decimal hours and preview start and end times ([a198f62](https://github.com/bart-sysf/timekeepr/commit/a198f62a347a4fc1476f94968d330fa853f63931))

# [1.3.0](https://github.com/bart-sysf/timekeepr/compare/v1.2.0...v1.3.0) (2026-12-09)


### Bug Fixes

* report empty optional references as required and never truncate an export ([425568a](https://github.com/bart-sysf/timekeepr/commit/425568acbc3c6291ed938085130ee99c7211d2be))


### Features

* add time entry, mileage entry and idempotency tables ([a657c98](https://github.com/bart-sysf/timekeepr/commit/a657c980b545bc48eb50af777c440096d3f4e946))
* compute start/end durations across offset changes ([e38fec3](https://github.com/bart-sysf/timekeepr/commit/e38fec372abe05c694d1c50fe27383e6467f3347))
* register, list, export and audit time and mileage entries ([1fd3a26](https://github.com/bart-sysf/timekeepr/commit/1fd3a263c32166e619f9483735b8e88ece45fa9a))
* serve time, mileage, registration, history and export routes ([c34d6cb](https://github.com/bart-sysf/timekeepr/commit/c34d6cb83357a77e4d5a50543d090aa291a8a6e3))
* store create responses under idempotency keys ([a86d60e](https://github.com/bart-sysf/timekeepr/commit/a86d60e1020de3de26330bd85429232ba1a81c4d))

# [1.2.0](https://github.com/bart-sysf/timekeepr/compare/v1.1.0...v1.2.0) (2026-12-09)


### Bug Fixes

* reload an edited customer in place and stack record tables on phones ([3a1ea68](https://github.com/bart-sysf/timekeepr/commit/3a1ea6802c487c26f0ddc387f055a2b9032e6d4a))
* surface restore conflicts, refetch the organization on reload and spell out the billability table ([d742021](https://github.com/bart-sysf/timekeepr/commit/d742021bc157e31c97447f82e5a8776909817a20))


### Features

* add billability resolution ([0d5dd76](https://github.com/bart-sysf/timekeepr/commit/0d5dd761af0a9ae02f756ebaf1207f254a39e9cc))
* add the catalog API and OpenAPI contract ([0e8439e](https://github.com/bart-sysf/timekeepr/commit/0e8439e050958e2f7375b3cd39004adc2ef504ed))
* add the catalog schema and queries ([9557163](https://github.com/bart-sysf/timekeepr/commit/9557163cdfef0e6beedf876aa9b1221031dfb221))
* add the catalog screens and organization settings ([130f261](https://github.com/bart-sysf/timekeepr/commit/130f261da6834791a6d45a1da22d52072e1307c5))
* add the catalog service ([e5ffaef](https://github.com/bart-sysf/timekeepr/commit/e5ffaef67df946a2ba7437dd5d81d2a2d391f5b7))

# [1.1.0](https://github.com/bart-sysf/timekeepr/compare/v1.0.0...v1.1.0) (2026-12-09)


### Bug Fixes

* keep an ended session anonymous instead of unavailable ([bf84594](https://github.com/bart-sysf/timekeepr/commit/bf84594dcfc19111ebc028ebf74b34837ca561f5))


### Features

* add external origin, trusted proxy and session settings ([dfab172](https://github.com/bart-sysf/timekeepr/commit/dfab172ee65536b441d904bb81b065d1de3ca884))
* add login, sessions, preferences and organization routes ([1f64f15](https://github.com/bart-sysf/timekeepr/commit/1f64f154011ae804c9877e441eca98e0b8eb4135))
* add the access schema, ids and CLI database access ([1bb7a8c](https://github.com/bart-sysf/timekeepr/commit/1bb7a8c285b4858c0d766806a9ec041ffe863ba2))
* add the audit recorder and the auth service ([03703e8](https://github.com/bart-sysf/timekeepr/commit/03703e8376380dfd877154c47f7ea53d20e02d9a))
* add the login screen, session guard and organization switcher ([fc04796](https://github.com/bart-sysf/timekeepr/commit/fc04796dff197b2eb5447d92427ea4ea0f2ccb17))
* add the M1 access acceptance test ([c05a720](https://github.com/bart-sysf/timekeepr/commit/c05a720ce725e00cbb21a8383af6867fbac0cf5e))
* add the provisioning CLI and admin service ([c3b0b8a](https://github.com/bart-sysf/timekeepr/commit/c3b0b8a0e7de113024aa2f2f38597d3aade7e5a9))
* document access, set the origin and extend the image smoke test ([e0a7981](https://github.com/bart-sysf/timekeepr/commit/e0a7981f8d102745d7557353ded264a0ca7b6307))
* document the access API in OpenAPI and test its routes ([ee7e6d1](https://github.com/bart-sysf/timekeepr/commit/ee7e6d13c9ad03268b8264c986631fd76aa38580))

# 1.0.0 (2026-12-09)


### Bug Fixes

* generate request ids server-side, exit cleanly on slow shutdown and healthcheck flag errors ([e20cbc9](https://github.com/bart-sysf/timekeepr/commit/e20cbc937ed81c944f03bdc6ea7d0ddf74301052))
* wrap the header for long Dutch labels and keep the settings panel on screen ([ff2c951](https://github.com/bart-sysf/timekeepr/commit/ff2c9510869856c2f71fb75c5cb2b22e7bd4ed26))


### Features

* add the app shell with theme and language switching ([bffbbb5](https://github.com/bart-sysf/timekeepr/commit/bffbbb5f16c7dbe44bf7fe1e202028107164c9f1))
* add the CI workflow and gated release pipeline ([dba05f8](https://github.com/bart-sysf/timekeepr/commit/dba05f8e8244d2ec73a667efb6a8b8e2362800ab))
* add the container image, compose file and Makefile ([9583c20](https://github.com/bart-sysf/timekeepr/commit/9583c20d478a72b0617890d9c2e4ea2fbe1f37f2))
* add the HTTP server, API envelope, SPA handler and release gate ([c5556dd](https://github.com/bart-sysf/timekeepr/commit/c5556dd2562b1a67601c363aa7a4916e22336ac1))
* add the SQLite database with embedded migrations and sqlc ([0f760d8](https://github.com/bart-sysf/timekeepr/commit/0f760d878237f219fadf2ec60ae4b868fe841d3d))
* add the timekeepr command, configuration, logging and lock ([2683773](https://github.com/bart-sysf/timekeepr/commit/2683773584c45aa779d30d3c9eeffaf8d077198d))
* describe the API in OpenAPI and lint it with Redocly ([35313ad](https://github.com/bart-sysf/timekeepr/commit/35313ad918b5d32e4769eb0a475d8522fd769e47))
* restyle the shell like sysf-keepr and move settings into a menu ([eae57c3](https://github.com/bart-sysf/timekeepr/commit/eae57c3ccb019baa4b958f7284f483d249ff120b))
* scaffold the web app with the dev runner and typed API client ([5f33c53](https://github.com/bart-sysf/timekeepr/commit/5f33c5394763765b566efb0111b5b791ba3963a1))
* style the shell with the TimeKeepr design tokens ([a9b0e36](https://github.com/bart-sysf/timekeepr/commit/a9b0e3658ccc77748c7d6327b054f0392c207df3))

# Changelog
