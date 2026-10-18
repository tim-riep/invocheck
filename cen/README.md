# Validation artefacts of EN 16931 (CEN)

invocheck checks EN 16931 with the validation artefacts that CEN publishes in
[ConnectingEurope/eInvoicing-EN16931](https://github.com/ConnectingEurope/eInvoicing-EN16931):
the Schematron of the rules of EN 16931 and of its bindings to UBL 2.1 and
UN/CEFACT CII D16B, compiled to XSLT. The XSLT of each release is taken over
unchanged from the release assets `en16931-ubl-<version>.zip` and
`en16931-cii-<version>.zip`:

| Directory | Release | Applies to the issue date (BT-2) |
|---|---|---|
| `en16931-1.3.13` | [validation-1.3.13](https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-1.3.13), 8 October 2024 | up to 14 May 2025 |
| `en16931-1.3.14.2` | [validation-1.3.14.2](https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-1.3.14.2), 15 June 2025 | 15 May 2025 to 14 November 2025 |
| `en16931-1.3.15` | [validation-1.3.15](https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-1.3.15), 20 October 2025 | 15 November 2025 to 14 May 2026 |
| `en16931-1.3.16` | [validation-1.3.16](https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-1.3.16), 13 April 2026 | 15 May 2026 to 14 November 2026 |
| `en16931-1.3.17` | [validation-1.3.17](https://github.com/ConnectingEurope/eInvoicing-EN16931/releases/tag/validation-1.3.17), 12 October 2026 | from 15 November 2026 |

Each file `<syntax>/xslt/EN16931-<SYNTAX>-validation.xslt` is the file of the
ZIP, `LICENSE.txt` the licence of the repository at the tag of the release:
European Union Public Licence (EUPL) version 1.2.

CEN gives no date from which a release applies. A release applies from the
date of the code lists of EN 16931 it contains (15 May, 15 November), until
the next one: 1.3.13 has the code lists of 15 November 2024, 1.3.14.2 of
15 May 2025, 1.3.15 of 15 November 2025, 1.3.16 of 15 May 2026; 1.3.17 has
codes that are newer than those of 15 May 2026. Of 1.3.14, 1.3.14.1 and
1.3.14.2, with the same code lists, only the last hotfix is taken. An invoice
issued before 15 November 2024 is checked with 1.3.13, with a warning
(BR-INVOCHECK-5).

`messages.xml` is not part of the artefacts: it holds the German texts of
their rules, which are written in English only. TestCENMessages keeps it
complete (`-update-cen-messages`).
