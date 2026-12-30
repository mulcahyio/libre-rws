# LibreDVT: known risks

Applies to: LibreDVT 0.4.0

This document lists the known risks of using this version. Read it before you
rely on a result. LibreDVT is a test tool, not a medical device. A pass says
what a system did in one test run; it does not prove that the system is secure
or conforms to DICOM.

**High:** can cause serious harm or a wrong decision even when LibreDVT is used
as described. **Medium:** can lead to a wrong conclusion, or expose data or a
system, in certain situations. **Low:** causes a wrong failure or extra work, or
is not known to be usable against LibreDVT.

## Risks to test results

| ID | Risk level | Description | Possible future mitigation |
|---|---|---|---|
| KR-01 | Medium | The post-quantum check can pass although the server still accepts an older key exchange, if that key exchange is one LibreDVT's OpenSSL 3.5 cannot offer. | Add a second probe tool that can offer more groups. |
| KR-02 | Medium | Post-quantum passes from LibreDVT 0.3.0 or earlier can be wrong. Repeat those tests with this version. | Mark old results in the web interface. |
| KR-03 | Medium | The MPPS test does not read back what the server stored. A server that answers "success" and then loses the data is not found. | Compare with the stored data where a system offers a way to read it. |
| KR-04 | Medium | Tests cover selected functions with fixed offers. A fault outside them is not found. For worklists, only the required search keys are used, and RAD-5 is the only IHE profile checked. | Add more test plans and profiles. |
| KR-05 | Medium | By default, a certificate whose revocation cannot be checked gives a warning, not a failure. | Set revocation to "require" for the target; review the default. |
| KR-06 | Low | LibreDVT cannot connect to a server that accepts only the key exchange SecP384r1MLKEM1024. The test fails although the server may be correct. | Support this group in all connections. |
| KR-07 | Low | The strictest post-quantum level (`cnsa`) fails wrongly against LibreDCM when LibreDCM uses the TLS policy `cnsa`. | Correct the check together with KR-06. |
| KR-08 | Low | A client key in OpenSSL's default ML-DSA format is refused with a misleading message. | Accept the format or correct the message. |
| KR-14 | Medium | During the validation of 0.4.0 the automatic tests failed once in 76 runs. The log did not record which test, so the cause is not known. 67 repeats did not fail. A rare fault in LibreDVT that affects a result cannot be excluded. | Test runs now keep the full log, so a further failure can be traced. Repeat a test before an important decision. |

## Risks to systems and data

| ID | Risk level | Description | Possible future mitigation |
|---|---|---|---|
| KR-09 | Medium | If a clinical system is registered as a "lab" target by mistake, LibreDVT can send test images and test procedure steps to it. | Ask for a second confirmation before the first test that writes data. |
| KR-10 | Medium | Uploaded files and reports are stored unencrypted on the server until someone deletes them. Real patient data uploaded by mistake stays readable there. | Encrypt the data folder; delete uploads after a set time. |
| KR-11 | Medium | Everyone uses the same admin password. LibreDVT cannot show who ran a test, deleted a result or accepted this document. | Add user accounts and an audit trail. |
| KR-12 | Medium | The web interface uses unencrypted HTTP unless a certificate is set up. If it is opened to a network that way, the password can be read. | Require HTTPS for any address other than the local computer. |
| KR-13 | Low | The container image has 16 known vulnerabilities rated high by their publishers, without a fix in Debian 13 on 2026-12-28. The one in glibc cannot be reached in the image as shipped; LibreDVT does not run the other affected packages. Adding language packages to the image can change this. | Update the image when Debian publishes fixes; check again at each release. |
| KR-15 | Medium | A worklist query to a clinical system without TLS sends real patient data over the network unencrypted. LibreDVT keeps no patient values from it, but this protects the reports, not the network. | Show a warning, or ask for confirmation, before such a query runs without TLS. |

## More information

- Assessment of the vulnerabilities: [cybersecurity file](https://github.com/mulcahyio/libre-rws/blob/master/docs/dhf/libredvt/cybersecurity.md)
- Full risk assessment: [risk management file](https://github.com/mulcahyio/libre-rws/blob/master/docs/dhf/libredvt/risk-management.md)
- Report a problem: [security policy](https://github.com/mulcahyio/libre-rws/blob/master/SECURITY.md)
