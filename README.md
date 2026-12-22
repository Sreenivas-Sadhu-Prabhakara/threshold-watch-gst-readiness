# Threshold Watch — GST Readiness

Log your turnover as you go. Threshold Watch checks it against the GST registration, composition and e-invoice (IRN) limits. It warns you before you cross each one, and once you have, it tells you what changes and by when. It also checks each consignment against the e-way bill limit.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, a set of free, open-source tools for small businesses. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/threshold-watch-gst-readiness/>

## What it does

- **Turnover log.** Log daily takings, weekly totals or monthly totals. Amounts can be typed as `4,25,000`, `4.25L` or `1.2 cr`, and are stored as integer paise. Enter a credit note as a negative amount.
- **Three lines, measured each day.** For the financial year from 1 April, it checks aggregate turnover against the registration, composition and e-invoice limits. Each line gets a meter, a percentage, the headroom left and a status: clear, watch, near, crossed or applies now.
- **Early warning.** There are two warning lines, at 75% and 90% by default. A run-rate projection (the last 90 days by default, since 1 April, or your own monthly forecast) names the day you are likely to cross each line. A crossing projected within 30 days counts as near.
- **Deadlines once crossed.** It records the day each line was crossed and what follows:
  - 30 days to apply for registration
  - for a business on the composition scheme, the day the option lapsed and the date the withdrawal intimation is due
  - the 1 April from which e-invoicing starts
- **Earlier years.** You can type in full-year totals from your books. Any year since 2017-18 above ₹5 crore means e-invoicing applies now, and a previous year above the registration limit shows liability already arose.
- **E-way bill check.** Enter the goods value, the tax and any exempt goods. It works out the consignment value as rule 138 defines it and says whether the load needs an e-way bill, or is close. There are separate inter-State and intra-State limits.
- **Month-by-month table** for the year so far, showing the month in which each line was crossed. **CSV import and export** of the log. A bad row is named and skipped.
- **As-of date.** Replay the log for any past day, or look ahead.

## Who it's for

Kirana stores, small distributors and growing retailers in India whose turnover is climbing towards a change of regime. It suits owners who keep their own books, or who want to see the change coming before their accountant tells them.

## The named rules it implements

| Rule | Instrument | In the tool |
| --- | --- | --- |
| Registration when aggregate turnover in a financial year exceeds ₹20 lakh (₹10 lakh in some special category States) | CGST Act 2017, s. 22(1) | Registration line; presets ₹20L / ₹10L, **editable** |
| ₹40 lakh limit for persons exclusively supplying goods (not ice cream, pan masala, tobacco; not adopted by every State) | Notification No. 10/2019-Central Tax | Default preset ₹40L, **editable — check current rules** |
| Apply for registration within 30 days of becoming liable | CGST Act 2017, s. 25(1) | Deadline = crossing day + 30 |
| Compulsory registration for inter-State taxable supplies, whatever the turnover | CGST Act 2017, s. 24(i) | Flag "inter-State supplies of goods" |
| Goods sold through an e-commerce operator that collects tax at source need registration whatever the turnover. Since 1 October 2023 a seller below the limit is excused if it sells within one State only and first gets an enrolment number on the portal | CGST Act 2017, s. 24(ix); [Notification 34/2023-Central Tax](https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-34-2023.pdf), 31 July 2023 | Stated on the registration line, by as-of date; **not checked** |
| Composition open if preceding-year aggregate turnover did not exceed ₹1.5 crore (lower in some special category States) | CGST Act 2017, s. 10(1); Notification No. 14/2019-Central Tax | Composition line, next-year eligibility; **editable** |
| Composition for suppliers of services, lower limit | CGST Act 2017, s. 10(2A) | Services preset ₹50L, **check current rules** |
| A restaurant, or a goods dealer whose other services are up to 10% of last year's turnover in the State or ₹5 lakh, whichever is higher, has the ₹1.5 crore limit | CGST Act 2017, s. 10(1) and its second proviso, from 1 February 2019 ([summary](https://taxguru.in/goods-and-service-tax/cgst-act-wef-01-02-2019.html)) | Preset "Restaurant, or goods with a small part of services"; the 10% is stated, **not checked** |
| No composition with inter-State outward supplies | CGST Act 2017, s. 10(2)(c) | Composition marked not open when flagged |
| No composition for services supplied through an e-commerce operator that collects tax at source. Goods through one are allowed within the State since 1 October 2023; before that any such sale ruled the scheme out. Restaurant orders on which the operator pays the GST under s. 9(5) are not barred | CGST Act 2017, s. 10(2)(d), as amended by the Finance Act 2023, in force by [Notification 28/2023-Central Tax](https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-28-2023.pdf), 31 July 2023; [Notification 36/2023-Central Tax](https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-36-2023.pdf), 4 August 2023 | Stated beside the eligibility line, by as-of date; **not checked** |
| Composition option lapses on the day turnover exceeds the limit | CGST Act 2017, s. 10(3) | Lapse day shown; tax invoices from then |
| Intimation of withdrawal, FORM GST CMP-04, within 7 days | CGST Rules 2017, r. 6 | Deadline shown, **labelled check current rules** |
| E-invoice (IRN) for B2B invoices if aggregate turnover in any preceding FY from 2017-18 exceeded ₹5 crore (from 1 Aug 2023) | CGST Rules 2017, r. 48(4); Notification No. 13/2020-Central Tax, as amended | E-invoice line; applies now / from next 1 April; **editable** |
| From 1 January 2027 an IRN also for self-invoices on reverse-charge purchases from unregistered persons and on imports of services, for a business already above ₹5 crore | Notification 04/2026-Central Tax ([summary](https://www.lkslaw.com/insights/updates/indirect-tax-update/e-invoice-requirements-amended), 29 October 2026) | Listed as an action on the e-invoice line from FY 2026-27 |
| E-way bill when consignment value exceeds ₹50,000; value includes tax, excludes exempt goods on the same invoice | CGST Rules 2017, r. 138 | E-way bill check; intra-State limit separate and **editable** |

All five limits are editable. Each "exceeds" test is strict: turnover exactly at a limit has not crossed it.

## Install and run

Go 1.25 or later, standard library only:

```sh
go build -o threshold-watch-gst-readiness .
./threshold-watch-gst-readiness            # open http://127.0.0.1:8080/
./threshold-watch-gst-readiness -addr 127.0.0.1:8137 -data ~/turnover.json
gofmt -l . && go vet ./... && go test ./...
```

Everything is stored in one JSON file (`-data`, default `./threshold-watch-gst-readiness-data.json`). Only your user account can read it, and it is written atomically. The tool binds to loopback and makes **no outbound network call**. It files nothing.

Layout:

- `internal/watch/` holds the rules as pure functions, with tests: money, the financial year, the log, the assessment, the e-way bill check and CSV.
- `server.go` and `store.go` hold the local JSON API and the data file.
- `web/` is the embedded interface.
- `docs/` is the GitHub Pages explainer.

## Scope and accuracy

What it does **not** do:

- **It does not file or connect to anything.** No GST portal, no IRP, no e-way bill portal. It tells you what is due; you do it.
- **It knows only what you log.** Aggregate turnover is all-India on your PAN: taxable, exempt and export supplies, plus inter-State supplies between your own branches, before GST. Leave something out and the tool cannot see it.
- **It does not decide which limit applies in your State.** The presets do not name States, because which States adopted the ₹40 lakh goods limit, and which count as special category for each test, has changed and is for you to confirm. Every limit is editable.
- **It tests only two reasons to register:** turnover, and inter-State supplies of goods. Other cases of compulsory registration under s. 24 are not tested; selling goods through an e-commerce operator is mentioned.
- **It does not test every composition condition.** It covers turnover and the inter-State bar. Other bars under s. 10(2) (non-taxable supplies, services through e-commerce operators that collect TCS, notified manufacturers) and the cap on services alongside goods are mentioned, not checked.
- **It does not test e-invoicing exemptions.** Some classes of taxpayer are exempt whatever their turnover. It does not apply the IRP reporting time limit for larger taxpayers either.
- **E-way bill check is by value only.** Movements that need an e-way bill whatever the value (inter-State job work, handicraft goods by an exempt dealer), exempted goods, Part B distance rules and validity periods are not modelled.
- **No tax computation.** It does not work out GST payable, rates or returns.
- **Projection is a straight line.** It is a run-rate over a window you choose, or your own monthly forecast. It does not model seasonality. Monthly totals are best dated on the last day of the month. The run-rate starts from the 1st of the month of your first entry.
- **The 30-day "near" window, the warning percentages and the 14-day minimum history before projecting** are this tool's conventions, not rules.

Confirm every limit and deadline with the GST portal, your jurisdictional office or a tax practitioner before you act. This is a planning aid, not legal or tax advice.

## Changes on 22 December 2026

- The composition line no longer says that selling goods through an e-commerce operator rules you out. That bar ended on 1 October 2023 for goods sold within the State.
- The preset for goods and services together set the composition limit at ₹50 lakh, which is for services under s. 10(2A). There is now a preset with ₹1.5 crore for restaurants and for goods with a small part of services. A saved limit is not changed: if you used the old preset, the composition line says so and offers the other limit in one click.

## License

MIT. See [LICENSE](LICENSE).
