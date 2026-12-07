# FA(3) schemas

Official Ministry of Finance schemas of the KSeF e-invoice, used by
`internal/convert/schema_test.go` to validate the XML that `ksef convert` writes,
and by `internal/fa3/codes_test.go` to check the code lists.
Downloaded 2026-12-01.

| File | Source | SHA-256 of the original |
|---|---|---|
| `schemat_FA(3)_v1-0E.xsd` | [CIRFMF/ksef-api](https://raw.githubusercontent.com/CIRFMF/ksef-api/main/faktury/schemy/FA/schemat_FA(3)_v1-0E.xsd) | `b646b6b525f51adf1bb2545f111fc8ca6e7aa6dd2f98948f1667d3695c06d958` |
| `StrukturyDanych_v10-0E.xsd` | [CIRFMF/ksef-api](https://raw.githubusercontent.com/CIRFMF/ksef-api/main/faktury/schemy/FA/bazowe/StrukturyDanych_v10-0E.xsd) | `cb08348374598e1e716e086c40d740390fb9e1bfa3aba1f4ec4cba0e1ef6d60f` |
| `ElementarneTypyDanych_v10-0E.xsd` | [CIRFMF/ksef-api](https://raw.githubusercontent.com/CIRFMF/ksef-api/main/faktury/schemy/FA/bazowe/ElementarneTypyDanych_v10-0E.xsd) | `8daf4d3771de200b26b697294cc906a2add3de9acfbbd97f4b1bd4fc0e5ecb2f` |
| `KodyKrajow_v10-0E.xsd` | [CIRFMF/ksef-api](https://raw.githubusercontent.com/CIRFMF/ksef-api/main/faktury/schemy/FA/bazowe/KodyKrajow_v10-0E.xsd) | `48be2a9f181d7ff80f185c62491ba12604c5cacbbe21af8e2aaaf2c585bbd214` |

The only change: the import in the FA(3) schema points at the local file, so
validation works offline. The three base schemas already refer to each other by
file name.

```sh
sed -i 's#schemaLocation="http://crd.gov.pl/xml/schematy/dziedzinowe/mf/2022/01/05/eD/DefinicjeTypy/#schemaLocation="#' 'schemat_FA(3)_v1-0E.xsd'
```
