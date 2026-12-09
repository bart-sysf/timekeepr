# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary: a sole proprietor who registers their own business hours and car trips several times a day or at the end of the day, at a desk on a laptop and on a phone right after a meeting or trip. Secondary: members of a small team in the same installation who register for themselves or each other, and an operator who installs and provisions TimeKeepr from a shell.

## Product Purpose

TimeKeepr replaces the spreadsheet a small business keeps for hours and business mileage. Users register work in seconds, see what is billable and not yet processed, and get complete period and annual totals, including a trip log for business travel with a privately owned car. Success: daily entry takes seconds, month-end billing preparation takes minutes, and annual numbers never need reconstructing.

## Positioning

Self-hosted, small and strictly quantitative: hours and kilometers, never money, invoices or HR. External agents register work through MCP under the same rules as the web interface.

## Operating Context

Daily quick entry and a spreadsheet-like week view; month-end selection, CSV export and marking work processed on the Billing page; yearly reports and the mileage trip log. Runs on a private server reached over a private network. Used in English and Dutch.

## Capabilities and Constraints

See docs/SPEC.md. Time by duration or start/end, mileage with origin, destination and purpose, billability defaults with overrides, processing, reports. English and Dutch, light and dark themes from the start. No external assets, fonts, analytics or telemetry. Dense business data: tables and forms must stay compact and fast to scan.

## Brand Commitments

The name is written TimeKeepr. No logo or brand colors exist yet. Voice: plain, direct and calm. Dutch copy uses "je". Visual language follows the maintainer's sysf-keepr (dark slate top bar, slate and sky, flat, tight 2–4px corners), with GitHub-style grays in dark mode, and one Settings menu in the header for theme and language.

## Evidence on Hand

None. No logo, screenshots, customers or real data exist; use synthetic data only and never invent testimonials or figures.

## Product Principles

1. Entry speed beats feature count.
2. Numbers are exact and always reconcile.
3. Outstanding work is visible by default, never hidden by a filter.
4. The same rules apply in the UI, the API and MCP.
5. Private and self-contained: nothing leaves the server.

## Accessibility & Inclusion

WCAG 2.2 AA. Keyboard-first entry, status never by color alone, reduced motion respected, both themes, and room for longer Dutch labels.
