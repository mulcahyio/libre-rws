# RWS fork of gonetdicom (base: upstream v0.17.0, MIT)

Fork maintained by Patrick Mulcahy, Mulcahy.io (dev@mulcahy.io).
Upstream: github.com/godicom-dev/gonetdicom, Copyright (c) 2026 godicom-dev,
MIT License (see LICENSE in this directory, unchanged).

Changes carried in this fork (each should be offered upstream as a PR):

1. `ServerConfig.SelectTransferSyntax` - lets the acceptor choose the transfer
   syntax per presentation context. Upstream always prefers Implicit VR Little
   Endian when it is proposed, which forces modalities to decompress (and makes
   lossy-JPEG senders fail).

2. `ServerConfig.AcceptCallingAE` - accept or reject an association by
   Calling AE Title and peer address (A-ASSOCIATE-RJ "calling AE not
   recognized"). `AssociationFromContext` gives handlers the calling AE,
   called AE and peer address. (Was planned item 4.)

3. ARTIM after an A-ASSOCIATE-RJ (`ServerConfig.ARTIMTimeout`, default
   `DefaultARTIMTimeout` = 10 s; issue #62, ANOM-015, found investigating #59,
   2026-12-13). Upstream closes the
   connection straight after sending the RJ. PS3.8 state Sta13 (action
   AE-8) has the acceptor start the ARTIM timer and wait for the requestor
   to close the transport connection, closing it itself only when ARTIM
   expires. (pynetdicom's intermittent "abort" after an RJ, issue #59, turned
   out to be a race inside pynetdicom and is not fixed by this.) Applies to every
   rejection path (AE titles, protocol version, user identity,
   `MaxConcurrentAssociations`); data the peer still sends is discarded
   (at most 64 KiB); server shutdown does not wait out ARTIM. Negative
   `ARTIMTimeout` keeps the old behaviour. Tests: `ae/artim_test.go`.

Planned:

2. Streaming C-MOVE/C-GET plans (iterator instead of `[]StoreRequest`) with
   Pending responses and C-CANCEL support.
3. C-GET: pass the negotiated transfer syntax to the handler; count failed
   C-STORE sub-operations.
5. Optional lazy decode of inbound C-STORE datasets (avoid holding raw + decoded).
