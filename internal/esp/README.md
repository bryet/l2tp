# internal/esp

A userspace ESP data path with UDP encapsulation. It protects and opens payloads
using keys negotiated by [`internal/ikev1`](../ikev1). It does not use the kernel
IPsec stack.

## Specifications

- [RFC 4303](https://www.rfc-editor.org/rfc/rfc4303) — ESP (packet format, ICV, anti-replay §3.4.3).
- [RFC 3948](https://www.rfc-editor.org/rfc/rfc3948) — UDP encapsulation of ESP (NAT-T).
- [RFC 4106](https://www.rfc-editor.org/rfc/rfc4106) — AES-GCM in ESP; [RFC 3602](https://www.rfc-editor.org/rfc/rfc3602) — AES-CBC in ESP.

## Packet paths

```mermaid
flowchart TD
    subgraph Encapsulate
      IN["inner IP packet + nextHeader"] --> PAD["pad to block · append ESP trailer<br/>(pad len, next header)"]
      PAD --> SEAL["AEAD seal (SPI‖seq as AAD)"]
      SEAL --> WRAP["prepend SPI + sequence · UDP-encap"]
    end
    subgraph Decapsulate
      RX["UDP-encapsulated ESP"] --> SPI{known SPI?}
      SPI -->|no| DROP1["drop (sentinel err)"]
      SPI -->|yes| RP{replay window ok?}
      RP -->|no| DROP2["drop (sentinel err)"]
      RP -->|yes| OPEN["AEAD open in place"]
      OPEN --> STRIP["strip trailer → inner IP + nextHeader"]
    end
```

`nextHeader` is the seam that makes this reusable: `4` (IP-in-IP) for the IKEv2
tunnel; **`17` (UDP)** for L2TP transport mode, where the SA protects L2TP/UDP
rather than a raw inner IP packet.

## API surface

- `SA` — one directional pair: `SPIOut`/`SPIIn`, `Out`/`In` `Transform`s.
  - `Encapsulate(inner, nextHeader) ([]byte, error)`
  - `Decapsulate(pkt) (inner []byte, nextHeader uint8, error)`
  - `ResetReplayWindow()` — for a rekey that restarts sequence numbers.
- `Transform` — the per-direction keyed cipher (built via
  [`transform.ESPCrypter`](../transform)).

## Implementation notes & caveats

- **This is the allocation-critical path.** `Encapsulate`/`Decapsulate` append
  into caller buffers and both AES-GCM paths are **one allocation per packet**
  (the returned buffer). `TestDataPathAllocationsGCM` guards this via
  `AllocsPerRun`; don't regress it. Key traps: passing a stack array as AEAD AAD
  or nonce escapes it to the heap (write the header into the output buffer and
  reuse that prefix as AAD instead), and reject paths use **pre-allocated sentinel
  errors** so a flood of bad datagrams allocates nothing.
- The two directions have separate prepared crypters and locks: the CBC/HMAC
  state is serialized even when a timer and the application send concurrently.
- The replay window follows RFC 4303 and is tracked per SA.
- **AES-CBC+HMAC is ~10× slower than GCM** on this path (see benchmarks), which is
  why GCM is the default; CBC exists for older peers.
