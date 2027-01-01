# A drive, from an export to a program

Written by hand for the end-to-end tests of `generate` and `serve`, in the form of an XML export of TIA Portal. TIA Portal did not make these files, and they describe no real plant.

| File | Is |
|---|---|
| `Drive.xml` | The data blocks `Drive` (standard access, with a value that nobody may write and the marker that `generate marker` shows) and `Recipe` (optimized access, so not in the code) |
| `manifest.json` | The offsets of `Drive`, worked out by hand |
| `plc/plc.go` | What `generate go` writes. The test compares it |
| `client/main.go` | A program with that code. It reads and writes a go-s7comm test server on loopback, which has the data block |
| `scenario.json` | What the values of `Drive` do in `serve`, and a fault |
| `watch/main.go` | A program with that code. It reads the changing values of `serve` |

After a change, from the root of the repository:

```sh
s7commctl generate marker e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --block Drive
s7commctl generate go e2e/testdata/drive/Drive.xml --manifest e2e/testdata/drive/manifest.json --writable Drive.Setpoint --output e2e/testdata/drive/plc/plc.go
```
