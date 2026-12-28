# Pre-Shipment Inspection & Certificate-of-Conformity Coordinator

Part of **Open MSME**, open-source tools for micro and small businesses in India and the Philippines (<https://sreenivas-sadhu-prabhakara.github.io/openmsme/>).

Kenya, Nigeria and Saudi Arabia hold goods at the port of entry when they arrive without a conformity certificate issued before shipping. Exporters usually find out when the buyer's cargo is stuck and paying demurrage. This tool:

- **Finds the scheme.** Choose a destination and type an HS code. You see the programme (Kenya PVoC, Nigeria SONCAP, Saudi SABER), each route, the items each route needs, the test standards *you* recorded for that code, and your list of inspection firms.
- **Estimates the Kenya PVoC fee.** It works out rate × declared FOB value, held between the minimum and maximum, in integer US cents, rounded half up to the cent. Lab test costs go on a separate line. The estimate is stamped DRAFT until you confirm each figure.
- **Keeps a file per shipment.** You book the inspection, upload test reports (stored on your machine under their SHA-256 and re-checked on every download), and record each certificate's number, issue date and expiry.
- **Says whether it can sail.** The answer is *ready*, *not ready* or *cannot say*, with each reason named. It checks against the sailing date, and against the arrival date if you give one.

## Who it's for

Exporters in India and the Philippines selling to Kenya, Nigeria or Saudi Arabia, especially small firms without a compliance desk, where the person booking the vessel is also the person chasing the certificate.

## The rules it implements

| Rule | Where the tool uses it | Source | Checked |
| --- | --- | --- | --- |
| Kenya PVoC: new inspection contracts from 9 Feb 2026; India and the Philippines remain in the programme | Kenya scheme | SGS, <https://www.sgs.com/en/news/2026/02/kenya-renews-mandate-for-pre-export-verification-of-conformity-services> | 2026-12-22 (catalog law check) |
| Kenya PVoC fee 0.6% / 0.55% / 0.5% of FOB for Routes A / B / C, USD 300 minimum, USD 3,500 maximum, excluding lab tests, licensing and registration (one source only: an inspection firm, not KEBS) | Fee estimate; editable settings, shipped **unconfirmed** | SGS, <https://www.sgs.com/en/news/2026/03/pca-2026-q1-three-year-kenyan-pvoc-contract-awarded-for-2026-2029-cycle> | 2026-12-22 |
| Kenya routes: A inspects and tests every consignment; B registers the product; C licenses the manufacturer | Route item lists; under B and C, whether this consignment is inspected or freshly tested is a question you answer | DHL, <https://www.dhl.com/discover/en-ke/logistics-advice/import-export-advice/importing-into-kenya--when-kebs-certification-is-required>; SGS datasheets in the same search | 2026-12-29 |
| Nigeria SONCAP: since 27 Mar 2026, applications start on the National Single Window (nsw.gov.ng); the accredited firm still generates the Product and SONCAP Certificates on the SON Portal; both are activated on the Single Window for Form M, PAAR and cargo clearance | First step; two "activated on the National Single Window" items that block sailing | SON, <https://son.gov.ng/2026/03/31/mandatory-migration-of-soncap-and-import-permit-processes-to-the-national-single-window-nsw-platform/> | 2026-12-22 |
| A SONCAP Certificate covers a single PAAR consignment and one entity | SONCAP Certificate is a per-consignment item | SON FAQ, <https://son.gov.ng/helpie_faq/is-it-possible-to-use-one-soncap-certificate-to-clear-multiple-consignments/> | 2026-12-29 |
| Intertek appointed for SONCAP in 2026; a notice posted 5 Aug 2026 says Bureau Veritas withdrew | Seeded firm list (BV seeded as *withdrawn* and not selectable for new files) | Intertek, <https://www.intertek.com/news/2026/intertek-appointed-by-the-standards-organisation-of-nigeria-son-to-deliver-soncap-conformity-assessment-services/>; the BV notice was not opened | 2026-12-22 |
| Saudi SABER: Product Certificate of Conformity about 1 year; Product/Importer Declaration 60 days, approved on the industry ministry's platform, needed before the shipment certificate for listed HS codes (required since 2022, list widened most recently Aug 2026); one Shipment Certificate per consignment | Three separate items; the declaration must be valid on the day the shipment certificate is issued; 365 and 60 days are editable, shipped **unconfirmed** | SGS, <https://www.sgs.com/en/news/2026/12/pca-2026-q4-understanding-saudi-arabias-product-importer-declaration-requirements>; HQTS, <https://www.hqts.com/saber-certificate-guide/> | 2026-12-22 |

**Shipped empty, because the sources disagree or could not be opened:** Kenya Route B registration and Route C licence validity (one and three years are both published), Nigeria Product Certificate validity by type (six to twelve months is quoted by inspection firms; not confirmed on SON's site), SONCAP Certificate validity, Saudi Shipment Certificate validity (a September 2026 SASO notice, reported as 90 days in a search result, could not be opened), and the oldest test report each scheme accepts. Type the expiry printed on the certificate, or set the figure yourself from your own papers.

**No HS code lists are shipped.** Which codes a scheme covers or exempts, the test standards they need, and whether the Saudi declaration applies are rules you enter, each with its source and the date you checked it.

## Install and run

Go 1.25 or later; standard library only.

```sh
go build -o pre-shipment-inspection-certificate .
./pre-shipment-inspection-certificate -addr 127.0.0.1:8080 -data ./pre-shipment-inspection-certificate-data.json
```

Open the address it prints. Tests: `go test ./...` (also `gofmt -l .` and `go vet ./...`).

**Your data.** Everything is in the one data file, mode 0600, readable only by your user account (and anyone with administrator rights on the machine). Uploaded reports sit in a folder beside it (`<data file>.files/`, mode 0700), named by SHA-256. Back both up together. The tool makes no outbound connection. A damaged, empty or versionless data file (including `null` or `{}`) is refused at start-up, not opened as empty. A stored report whose hash no longer matches is refused on download.

## How it guards against a wrong answer

1. **"No certificate needed" from missing data.** An HS code with no rule of yours reads *not in this tool's data*, and the file cannot read ready. A destination the tool does not cover reads "no scheme in this tool's data", never "none needed". An exemption shows only as *your rule says exempt*, with its source.
2. **"Ready" when something is missing or late.** Every needed item must be done. An inspection booked or done after sailing blocks. So does a per-consignment certificate dated after sailing, an expiry before sailing or arrival, a date earlier than the item it depends on, or a Saudi declaration that had expired when the shipment certificate was issued. A question nobody answered ("is this consignment inspected under Route B?") gives *cannot say*. "Not needed" requires the name of whoever said so. A firm marked withdrawn blocks a file whose certificate is not yet issued.
3. **A wrong fee.** Integer cents and basis points. Half-up rounding is stated and tested. The minimum and maximum are applied and named. Lab cost is never folded in. Typed numbers accept commas only as Indian or international thousands separators: `1,5`, `80,50` and `1,00,00` are refused with the typed text quoted back.
4. **A stale figure.** An expiry estimated from a setting (issue date + validity − 1 day) stores the value it used. If the setting is unconfirmed, or has changed since, the file reads *cannot say*. Changing a setting names every file still carrying the old estimate, and clears its confirmation.
5. **A wrong or stale test report.** No report blocks the file. A report older than your limit at sailing blocks it. If no limit is set, the file says so. A standard listed in your HS rule that no uploaded report names blocks it. Case, spaces and punctuation are ignored, but every number must match whole: `IEC 60335-2-1` is met by `IEC 60335-2-1:2010`, not by `IEC 60335-2-14`.
6. **One thing typed two ways.** `8504.40.10`, `8504 40 10` and `85044010` are one code. A firm name that differs from one already listed only in case, spaces or punctuation is refused. A wider HS rule that also matches is shown beside the answer. A per-consignment certificate number (Kenya CoC, SONCAP Certificate, Saudi Shipment Certificate) recorded on two files of the same scheme, however it is typed, blocks both files until one is corrected.

## Scope and accuracy: what it does NOT do

- It does not connect to the SABER platform, the SON Portal, Nigeria's National Single Window, KEBS or any inspection firm's system, and it does not apply for, book or file anything. "Booked" and "issued" mean *you recorded it*.
- It does not know which HS codes each scheme covers, and it ships no product lists or test standards.
- It estimates a fee only for Kenya PVoC, from one inspection firm's published figures. It holds no fee data for SONCAP or SABER. It does not convert currencies: FOB is typed in US dollars.
- A product-level certificate (Kenya registration or licence, Nigeria Product Certificate, Saudi PCoC) is typed into each shipment file separately. Nothing links it across files.
- Other destinations' programmes (Ghana, Uganda, Tanzania, Iraq and others) are not covered.
- It does not make a consignment compliant or certified. It reports only what you typed, against figures you are responsible for checking.

Licence: MIT.
