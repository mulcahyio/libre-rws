| Requirement | Status | Tagged tests | Passed in the engine log | Manual record |
|---|---|---|---|---|
| DVT-SRS-001 | Active | TestValidateCommandDirectories, TestValidateNonDICOMNotPassedToIODValidators | 2 of 2 |  |
| DVT-SRS-002 | Active | TestParseDciodvfyRealOutput, TestEnginePositiveControlsPerFile | 2 of 2 |  |
| DVT-SRS-003 | Active | TestEnginePositiveControlsPerFile | 1 of 1 |  |
| DVT-SRS-004 | Active | TestParseDcentvfyRealOutput, TestEnginePositiveControlConsistency | 2 of 2 |  |
| DVT-SRS-005 | Active | TestParseDciodvfyRealOutput | 1 of 1 |  |
| DVT-SRS-006 | Active | TestValidateNonDICOMNotPassedToIODValidators, TestEnginePositiveControlsPerFile | 2 of 2 |  |
| DVT-SRS-007 | Active | TestDicom3toolsUntrustworthyOutputIsEngineError, TestValidateEngineFailuresNeverPass, TestValidationFinish | 3 of 3 |  |
| DVT-SRS-008 | Active | TestVersionsReported, TestEngineVersionsAndBuiltInStandard | 2 of 2 |  |
| DVT-SRS-009 | Active | TestEnginePositiveControlsPerFile, TestDecideVerdictRules, TestValidationFinish | 3 of 3 |  |
| DVT-SRS-020 | Active | TestTargetsDefaultToProduction | 1 of 1 |  |
| DVT-SRS-021 | Active | TestNetworkPositiveControls, TestEchoAndRejectFailures, TestHappyPathPasses | 3 of 3 |  |
| DVT-SRS-022 | Active | TestNetworkPositiveControls, TestHappyPathPasses, TestStoreMoveCompareFailures | 3 of 3 |  |
| DVT-SRS-023 | Active | TestNetworkPositiveControls, TestHappyPathPasses | 2 of 2 |  |
| DVT-SRS-024 | Active | TestNetworkPositiveControls, TestHappyPathPasses, TestStoreMoveCompareFailures | 3 of 3 |  |
| DVT-SRS-025 | Active | TestNetworkPositiveControls, TestHappyPathPasses, TestNativeReencodingIsNotedNotFailed, TestStoreMoveCompareFailures | 4 of 4 |  |
| DVT-SRS-026 | Active | TestNetworkPositiveControls | 1 of 1 |  |
| DVT-SRS-027 | Active | TestRealV01RejectReadsTheRJ, TestNetworkPositiveControls, TestEchoAndRejectFailures, TestHappyPathPasses | 4 of 4 |  |
| DVT-SRS-028 | Active | TestNetworkTargetDownAndProductionGuard, TestProductionGuard | 2 of 2 |  |
| DVT-SRS-029 | Active | TestPeerTimeoutPassedAndBounded, TestNetworkTargetDownAndProductionGuard, TestEchoAndRejectFailures | 3 of 3 |  |
| DVT-SRS-030 | Active | TestStorageSCPRejectsWrongAETitles | 1 of 1 |  |
| DVT-SRS-040 | Active | TestParseGoodPlan, TestParseRejectsMistakesBeforeRunning, TestResolveFilesEveryPatternMustMatch | 3 of 3 |  |
| DVT-SRS-041 | Active | TestRunCommandExitStatusAndOutputs, TestCLIAndWebGiveTheSameResult, TestHappyPathPasses | 3 of 3 |  |
| DVT-SRS-042 | Active | TestRunFinish, TestUnknownTargetMeansStepsNotRun | 2 of 2 |  |
| DVT-SRS-043 | Active | TestRunCommandExitStatusAndOutputs, TestJUnit | 2 of 2 |  |
| DVT-SRS-044 | Active | TestRunCommandExitStatusAndOutputs, TestHTMLReportSelfContained | 2 of 2 |  |
| DVT-SRS-045 | Active | TestResultsNewestFirstAndDelete, TestUploadValidateAndDelete | 2 of 2 |  |
| DVT-SRS-060 | Active | TestUploadValidateAndDelete | 1 of 1 | yes |
| DVT-SRS-061 | Active | TestEverythingButLoginAndHealthNeedsSession, TestRefusesToStartWithoutPassword, TestSessionExpiresAfterIdle | 3 of 3 |  |
| DVT-SRS-062 | Active | TestCSRFAndLoginRateLimit, TestTargetsPageKeepsSecretsByReference | 2 of 2 |  |
| DVT-SRS-063 | Active | TestComposePublishesOnLocalhostByDefault | 1 of 1 |  |
| DVT-SRS-064 | Active | TestImageIsPinnedNonRootAndOffline, TestEngineVersionsAndBuiltInStandard | 2 of 2 | yes |
| DVT-SRS-065 | Active | TestImageIsPinnedNonRootAndOffline | 1 of 1 |  |
| DVT-SRS-066 | Active | TestUploadValidateAndDelete | 1 of 1 |  |
| DVT-SRS-080 | Active | TestNoLibreDCMDICOMLibraries | 1 of 1 |  |
| DVT-SRS-081 | Active | none | 0 of 0 | yes |
| DVT-SRS-090 | Active | TestAssociateOutputSchemaFailsClosed, TestRealAssociateNegotiation, TestAssociatePositiveControls | 3 of 3 |  |
| DVT-SRS-091 | Active | TestRealAssociateNegotiation, TestAssociatePositiveControls | 2 of 2 |  |
| DVT-SRS-092 | Active | TestRealAssociateRejectAbortCloseGarbageSilence, TestAssociateExpectedRejection | 2 of 2 |  |
| DVT-SRS-093 | Active | TestRealAssociateNegotiation, TestAssociatePositiveControls | 2 of 2 |  |
| DVT-SRS-094 | Active | TestRealAssociateNegotiation, TestAssociatePositiveControls | 2 of 2 |  |
| DVT-SRS-095 | Active | TestRealAssociateRejectAbortCloseGarbageSilence, TestAssociateAbortCloseGarbageTimeoutAndRelease | 2 of 2 |  |
| DVT-SRS-096 | Active | TestAssociateAbortCloseGarbageTimeoutAndRelease | 1 of 1 |  |
| DVT-SRS-100 | Active | TestAssociateTLSArgumentsArePathsOnly, TestRealTLSVerification, TestRealTLSVersions, TestRealV01EchoOverTLS, TestRealDICOMwebOverTLS | 5 of 5 |  |
| DVT-SRS-101 | Active | TestRealTLSVerification, TestRealDICOMwebOverTLS, TestLoadSecretsChecksCAAndClientKeyPair | 3 of 3 |  |
| DVT-SRS-102 | Active | TestRealTLSVerification, TestRealDICOMwebOverTLS | 2 of 2 |  |
| DVT-SRS-103 | Active | TestNoTLSVerificationBypass, TestTargetFormsUseTheTargetFileSchema | 2 of 2 |  |
| DVT-SRS-104 | Active | TestAssociateTLSArgumentsArePathsOnly, TestRealMutualTLS, TestRealDICOMwebOverTLS, TestLoadSecretsChecksCAAndClientKeyPair | 4 of 4 |  |
| DVT-SRS-105 | Active | TestTLSProbeOutputSchemaAndNoCredentials, TestTLSProbeWebSchema, TestRealTLSReject, TestRealDICOMwebOverTLS, TestProbeVerdictTable, TestTLSRejectStep | 6 of 6 |  |
| DVT-SRS-106 | Active | TestTLSProbeOutputSchemaAndNoCredentials, TestTLSProbeWebSchema, TestRealTLSReject, TestRealDICOMwebOverTLS, TestTLSRejectStep | 5 of 5 |  |
| DVT-SRS-107 | Active | TestReportsShowRealDIMSEAndTLSEvidence, TestRealTLSVerification, TestRealV01EchoOverTLS, TestRealDICOMwebOverTLS | 4 of 4 |  |
| DVT-SRS-108 | Active | TestRealSCPTLSDuringMove, TestTLSMoveNeedsSCPCertificate | 2 of 2 |  |
| DVT-SRS-110 | Active | TestDICOMwebBaseURLRules, TestV01TargetRecordLoadsAsDIMSE | 2 of 2 |  |
| DVT-SRS-111 | Active | TestRealDICOMwebHappyPath | 1 of 1 |  |
| DVT-SRS-112 | Active | TestBearerOverClearTextRefusedBeforeEngine, TestBearerOverHTTPOnlyToLoopback | 2 of 2 |  |
| DVT-SRS-113 | Active | TestQidoOutputSchemaFailsClosed, TestRealDICOMwebHappyPath | 2 of 2 |  |
| DVT-SRS-114 | Active | TestRealDICOMwebHappyPath, TestRealQidoMalformedResponsesFail, TestQidoNoMatchAndPaging, TestQidoPositiveControls | 4 of 4 |  |
| DVT-SRS-115 | Active | TestRealDICOMwebHappyPath, TestRealQidoMalformedResponsesFail, TestQidoPositiveControls | 3 of 3 |  |
| DVT-SRS-116 | Active | TestRealQidoMalformedResponsesFail, TestQidoPositiveControls | 2 of 2 |  |
| DVT-SRS-117 | Active | TestRealDICOMwebHappyPath, TestRealQidoMalformedResponsesFail, TestQidoNoMatchAndPaging, TestQidoPositiveControls | 4 of 4 |  |
| DVT-SRS-118 | Active | TestQidoOutputSchemaFailsClosed, TestReportsShowRealDICOMwebEvidence, TestRealDICOMwebHappyPath | 3 of 3 |  |
| DVT-SRS-119 | Active | TestWadoOutputSchemaFailsClosed, TestRealDICOMwebHappyPath | 2 of 2 |  |
| DVT-SRS-120 | Active | TestRealWadoMalformedResponsesFail | 1 of 1 |  |
| DVT-SRS-121 | Active | TestRealDICOMwebHappyPath, TestRealWadoMalformedResponsesFail, TestStowThenQidoWadoFromStore | 3 of 3 |  |
| DVT-SRS-122 | Active | TestRealWadoMalformedResponsesFail, TestStowThenQidoWadoFromStore | 2 of 2 |  |
| DVT-SRS-123 | Active | TestRealDICOMwebHappyPath, TestRealWadoMalformedResponsesFail, TestStowThenQidoWadoFromStore | 3 of 3 |  |
| DVT-SRS-124 | Active | TestRealDICOMwebHappyPath, TestRealWadoMalformedResponsesFail, TestWadoMetadata | 3 of 3 |  |
| DVT-SRS-125 | Active | TestRealWadoMalformedResponsesFail, TestStowThenQidoWadoFromStore | 2 of 2 |  |
| DVT-SRS-126 | Active | TestWadoOutputSchemaFailsClosed, TestRealDICOMwebHappyPath, TestStowThenQidoWadoFromStore | 3 of 3 |  |
| DVT-SRS-127 | Active | TestRealWadoMalformedResponsesFail, TestStowThenQidoWadoFromStore | 2 of 2 |  |
| DVT-SRS-128 | Active | TestStowOutputSchemaFailsClosed, TestRealDICOMwebHappyPath | 2 of 2 |  |
| DVT-SRS-129 | Active | TestReportsShowRealDICOMwebEvidence, TestRealStowControls, TestStowPositiveControls | 3 of 3 |  |
| DVT-SRS-130 | Active | TestRealStowControls, TestStowPositiveControls | 2 of 2 |  |
| DVT-SRS-131 | Active | TestRealStowControls, TestStowPositiveControls | 2 of 2 |  |
| DVT-SRS-132 | Active | TestRealDICOMwebHappyPath, TestRealStowControls, TestStowPositiveControls, TestStowVerifyRetrieve | 4 of 4 |  |
| DVT-SRS-133 | Active | TestStowOutputSchemaFailsClosed, TestRealStowControls, TestStowRefusesNonDICOMWithoutSending | 3 of 3 |  |
| DVT-SRS-134 | Active | TestRealStowControls, TestDICOMwebDataStepsLabOnly, TestStepProtocolTableMatchesRunner | 3 of 3 |  |
| DVT-SRS-135 | Active | TestRealDICOMwebHappyPath, TestStowThenQidoWadoFromStore | 2 of 2 |  |
| DVT-SRS-136 | Active | TestStowOutputSchemaFailsClosed, TestRealDICOMwebHappyPath, TestStowPositiveControls | 3 of 3 |  |
| DVT-SRS-140 | Active | TestRunWithTargetFileKeepsSecretsOutOfArtefacts, TestV02PlanRulesRejectBeforeRunning, TestTargetFileYAMLSameSchema, TestTargetSchemaIsStrict, TestTargetFormsUseTheTargetFileSchema | 5 of 5 |  |
| DVT-SRS-141 | Active | TestSecretFileProblemsFailBeforeConnecting, TestLoadSecretsChecksEveryReferencedFile, TestRevocationSettings, TestTargetFileYAMLSameSchema, TestTargetSchemaIsStrict, TestTargetFormsUseTheTargetFileSchema, TestTargetsPageKeepsSecretsByReference | 7 of 7 |  |
| DVT-SRS-142 | Active | TestRunWithTargetFileKeepsSecretsOutOfArtefacts, TestBundledV01PlanParsesUnchanged, TestCheckTargetMatchesStepTypeToProtocol, TestParseV02StepTypes, TestV02PlanRulesRejectBeforeRunning, TestPlanMustFitTargetProtocol, TestStepProtocolTableMatchesRunner | 7 of 7 |  |
| DVT-SRS-143 | Active | TestFastRefusalReportedAsReceived, TestReportsShowRealDICOMwebEvidence, TestReportsShowRealDIMSEAndTLSEvidence, TestEvidenceCheckClosedValueSets, TestEvidenceFieldNamesMatchTheModel, TestV01StepsKeepTheirJSON | 6 of 6 |  |
| DVT-SRS-144 | Active | TestApplyEvidenceSetsStatusFromVerdictOnly, TestDecideStepVerdictRule | 2 of 2 |  |
| DVT-SRS-145 | Active | TestRealCLIAndWebGiveTheSameResult, TestEndpointIdentity, TestReportsShowFailuresTargetAndIdentity, TestReportsShowRealDICOMwebEvidence, TestReportsShowRealDIMSEAndTLSEvidence, TestStoredV01RunLoadsAndRendersUnchanged | 6 of 6 | yes |
| DVT-SRS-146 | Active | TestRealCLIAndWebGiveTheSameResult, TestCLIAndWebGiveTheSameResult, TestPlansPageListsBundledExamplePlans, TestTargetFormsUseTheTargetFileSchema, TestTargetsPageKeepsSecretsByReference | 5 of 5 | yes |
| DVT-SRS-150 | Active | TestAssociateOutputSchemaFailsClosed, TestTLSProbeOutputSchemaAndNoCredentials, TestDICOMwebWorkerFailuresAreEngineErrors, TestQidoOutputSchemaFailsClosed, TestStowOutputSchemaFailsClosed, TestWadoOutputSchemaFailsClosed, TestRealAssociateRejectAbortCloseGarbageSilence, TestRealQidoMalformedResponsesFail, TestRealWadoMalformedResponsesFail, TestMwlResultSchemaFailsClosed, TestAssociateAbortCloseGarbageTimeoutAndRelease, TestSecretFileProblemsFailBeforeConnecting | 12 of 12 |  |
| DVT-SRS-151 | Active | TestRealQidoMalformedResponsesFail, TestRealStowControls, TestQidoPositiveControls | 3 of 3 |  |
| DVT-SRS-152 | Active | TestRunWithTargetFileKeepsSecretsOutOfArtefacts, TestPEMKeyIsRedacted, TestShortFormsAndNilSet, TestTokenAndEncodingsAreRedacted, TestRenderScansEveryArtefactBeforeWriting, TestReportsShowFailuresTargetAndIdentity, TestRealDICOMwebSecretsNeverInArtefacts, TestTLSMoveNeedsSCPCertificate, TestSecretInjectedIntoOutputIsRedactedAndFailsTheRun, TestTargetsPageKeepsSecretsByReference | 10 of 10 | yes |
| DVT-SRS-153 | Active | TestAssociateTLSArgumentsArePathsOnly, TestQidoOutputSchemaFailsClosed, TestWorkerNeverGetsSecretsOnArgvOrEnv, TestRealDICOMwebSecretsNeverInArtefacts | 4 of 4 |  |
| DVT-SRS-154 | Active | TestParseV02StepTypes, TestV02PlanRulesRejectBeforeRunning, TestRealQidoMalformedResponsesFail, TestRealWadoMalformedResponsesFail | 4 of 4 |  |
| DVT-SRS-155 | Active | TestRealAssociateNegotiation, TestRealDICOMwebHappyPath | 2 of 2 |  |
| DVT-SRS-156 | Active | TestBundledExamplePlans, TestPlansPageListsBundledExamplePlans | 2 of 2 | yes |
| DVT-SRS-157 | Active | TestReportPrintsAllEvidence | 1 of 1 | yes |
| DVT-SRS-158 | Active | TestWorkerSendsLibreDVTIdentification, TestImplementationIdentification | 2 of 2 |  |
| DVT-SRS-159 | Active | TestConformanceStatementCheckFindsDifferences, TestConformanceStatementMatchesCode | 2 of 2 |  |
| DVT-SRS-160 | Active | TestOpenSSLSelfCheck, TestCheckOpenSSL, TestTLSPQOpenSSLEngineError | 3 of 3 |  |
| DVT-SRS-161 | Active | none | 0 of 0 | yes |
| DVT-SRS-165 | Active | TestPQProbeWorkerContract, TestPQProbeDICOMweb, TestPQProbeGoPeers, TestPQProbeMutualTLS, TestPQProbeOpenSSLPeers | 5 of 5 | yes |
| DVT-SRS-166 | Active | TestGroupClassTable, TestParseSClientClassicalRefusal, TestParseSClientEngineErrors, TestParseSClientRecordedOutput, TestPQProbeTLS12Curves | 5 of 5 |  |
| DVT-SRS-167 | Active | TestCertAlgorithms, TestCertAlgorithmsMLDSA, TestSigTypeStatus, TestPQCertificatesGoPeers, TestPQMLDSAPeers, TestTLSPQCertificates, TestTLSPQUnrecognisedNeverPasses | 7 of 7 |  |
| DVT-SRS-168 | Active | TestPQCNSAPeers, TestPQCertificatesGoPeers, TestPQProbeGoPeers, TestPQProbeOpenSSLPeers, TestTLSPQCNSACipherAndGroup, TestTLSPQCertificates, TestTLSPQJavaRefusal, TestTLSPQLevels | 7 of 8 **CHECK** |  |
| DVT-SRS-169 | Active | TestNoQuantumSafeWording, TestReportsShowProbes, TestTLSPQMessages | 3 of 3 |  |
| DVT-SRS-170 | Active | TestReportsShowProbes, TestTLSPQClientCertificateReported, TestIdentityProbe | 3 of 3 |  |
| DVT-SRS-171 | Active | TestClientAuthFailsClosed, TestClientAuthRecordedOutput, TestReportsShowClientAuth, TestPQClientAuthRepeated, TestPQClientAuthStep, TestTLSPQClientAuth | 6 of 6 | yes |
| DVT-SRS-172 | Active | TestClientCertificateFile, TestReportsShowClientAuth, TestPQClientAuthStep, TestTLSPQClientCertificateReported | 4 of 4 | yes |
| DVT-SRS-173 | Active | TestParseSClientClassicalRefusal, TestParseSClientJavaRefusal, TestTLSPQJavaRefusal | 3 of 3 | yes |
| DVT-SRS-174 | Active | TestParseSClientClassicalRefusal, TestPQProbeNeedsKeyShare, TestPQProbeOpenSSLPeers, TestClassicalRefusedNeedsConfirmation, TestTLSPQConfirmsClassicalRefusal, TestTLSPQLevels | 5 of 6 **CHECK** |  |
| DVT-SRS-175 | Active | TestTLSLegacyCipherArgs, TestRealLegacyCiphers, TestLegacyCipherArgs, TestLegacyCipherIgnoresProbes, TestLegacyCipherSetting, TestTLSSettingsDefaults | 6 of 6 |  |
| DVT-SRS-176 | Active | TestRealLegacyCiphers, TestHandshakeFailuresByTargetAndAE, TestNoHandshakeFailures | 3 of 3 |  |
| DVT-SRS-177 | Active | TestRealOldVersionProbesRefused, TestOldVersionProbesSetting, TestTLSSettingsDefaults | 3 of 3 |  |
| DVT-SRS-180 | Active | TestCheckRevocationCases, TestCheckRevocationRecorded, TestRevocationLookups, TestRealRevocation, TestRealRevocationLookupFailures, TestRevocationInRun, TestRevocationLinePartly, TestRevocationOnV02Steps, TestRevocationReported, TestRevocationSettings | 10 of 10 |  |
| DVT-SRS-181 | Active | TestRevocationLookups, TestRealRevocation, TestRealRevocationLookupFailures, TestRevocationSettings | 4 of 4 |  |
| DVT-SRS-182 | Active | TestDecodeProbeErrors, TestDecodeProbeRecorded, TestRealRevocation, TestRevocationInRun, TestRevocationOnV02Steps | 5 of 5 |  |
| DVT-SRS-185 | Active | TestBundledPQCReadinessPlans, TestPQCReadinessAuditDICOMweb, TestPQCReadinessAuditDIMSE, TestPlansPageListsBundledExamplePlans | 4 of 4 | yes |
| DVT-SRS-186 | Active | TestGroupClassTable, TestPQProbeWorkerContract, TestReportsShowAuthentication, TestPQCNSAPeers, TestTLSPQCNSACipherAndGroup | 5 of 5 |  |
| DVT-SRS-187 | Active | TestCertAlgorithmsMLDSA, TestPQMLDSAPeers | 2 of 2 |  |
| DVT-SRS-188 | Active | TestAuthSummary, TestCertAlgorithmsMLDSA, TestReportsShowAuthentication, TestPQMLDSAPeers | 4 of 4 |  |
| DVT-SRS-189 | Active | TestPQProbeWorkerContract, TestParseSClientTLS12Offer, TestPQProbeGoPeers, TestPQProbeOpenSSLPeers, TestPQProbeTLS12Curves, TestTLSPQClassicalFindings, TestTLSPQLevels, TestPQCReadinessAuditDICOMweb, TestPQCReadinessAuditDIMSE | 8 of 9 **CHECK** |  |
| DVT-SRS-190 | Active | TestRealMppsProductionSendsNothing, TestMppsLabOnly | 2 of 2 |  |
| DVT-SRS-191 | Active | TestRealMwlRequest, TestMwlProductionGuard | 2 of 2 |  |
| DVT-SRS-192 | Active | TestMwlArguments, TestMwlMaskedCallWithholdsWorkerText, TestMwlOrderNotAskedFor, TestRealMwlProductionKeepsNoValue, TestRealMwlProfileRAD5, TestMwlProductionValuesRefused | 6 of 6 |  |
| DVT-SRS-193 | Active | TestRealMppsMessages, TestMppsSyntheticValues | 2 of 2 |  |
| DVT-SRS-194 | Active | TestRealMppsFromWorklist, TestMppsFromWorklist | 2 of 2 |  |
| DVT-SRS-195 | Active | TestMWLPlanFields, TestMppsSchema | 2 of 2 |  |
| DVT-SRS-196 | Active | TestFastRefusalReportedAsReceived, TestMppsPassAndEvidence, TestMwlPassAndEvidence | 3 of 3 |  |
| DVT-SRS-197 | Active | TestRealMppsOverTLS, TestRealMwlOverTLS | 2 of 2 |  |
| DVT-SRS-198 | Active | TestMppsPassAndEvidence, TestMwlPassAndEvidence | 2 of 2 |  |
| DVT-SRS-200 | Active | TestMwlArguments, TestMWLPlanFields, TestRealMwlRequest, TestMwlPassAndEvidence, TestMwlResultSchemaFailsClosed | 5 of 5 |  |
| DVT-SRS-201 | Active | TestRealMwlPositiveControls, TestWorkerMwlRules, TestMwlFailures | 3 of 3 |  |
| DVT-SRS-202 | Active | TestRealMwlPositiveControls, TestWorkerMwlRules, TestMwlFailures | 3 of 3 |  |
| DVT-SRS-203 | Active | TestRealMwlPositiveControls, TestWorkerMwlRules, TestMwlFailures | 3 of 3 |  |
| DVT-SRS-204 | Active | TestMWLPlanFields, TestRealMwlPositiveControls, TestMwlEmptyWorklist, TestMwlFailures | 4 of 4 |  |
| DVT-SRS-205 | Active | TestRealMwlLimit, TestWorkerMwlRules, TestMwlFailures | 3 of 3 |  |
| DVT-SRS-206 | Active | TestRealMwlPositiveControls, TestWorkerMwlRules, TestMwlFailures | 3 of 3 |  |
| DVT-SRS-207 | Active | TestMwlArguments, TestRealMwlProfileRAD5, TestWorkerMwlRules, TestMwlProfileFactsAreChecked, TestMwlProfileRAD5 | 5 of 5 |  |
| DVT-SRS-220 | Active | TestRealMppsAroundStore, TestRealMppsFromWorklist, TestRealMppsMessages, TestRealMppsNoContext, TestMppsNoAssociation, TestMppsPassAndEvidence, TestMppsPhases | 7 of 7 |  |
| DVT-SRS-221 | Active | TestRealMppsPositiveControls, TestMppsVerdicts | 2 of 2 |  |
| DVT-SRS-222 | Active | TestRealMppsMessages, TestRealMppsPositiveControls, TestMppsPassAndEvidence, TestMppsVerdicts | 4 of 4 |  |
| DVT-SRS-223 | Active | TestRealMppsPositiveControls, TestMppsNoCreditWithoutValidRequests, TestMppsVerdicts | 3 of 3 |  |
| DVT-SRS-224 | Active | TestRealMppsAroundStore, TestMppsPhases | 2 of 2 |  |
| DVT-SRS-225 | Active | TestRealMppsPositiveControls, TestMppsCleanup, TestMppsPhases, TestMppsUnfinishedStart, TestMppsWorkerFailure | 5 of 5 |  |
| DVT-SRS-226 | Active | TestTestIDConfiguration, TestTestIDSettings | 2 of 2 |  |
| DVT-SRS-227 | Active | TestRealMppsMessages, TestMppsUsesTestIDSettings, TestTestIDsAreNeverReused, TestWorklistOrderTakesNoTestID | 4 of 4 |  |
| DVT-SRS-228 | Active | TestTestIDConfiguration, TestMppsUsesTestIDSettings, TestTestIDSettings | 3 of 3 |  |
| DVT-SRS-280 | Active | TestKnownRisksDocument | 1 of 1 |  |
| DVT-SRS-281 | Active | TestImageHoldsKnownRisks, TestRisksCommand, TestKnownRisksPage | 3 of 3 |  |
| DVT-SRS-282 | Active | TestKnownRisksPopup | 1 of 1 |  |
| DVT-SRS-283 | Active | TestImageHoldsKnownRisks, TestRisksCommand, TestKnownRisksBelongToTheRelease | 3 of 3 |  |

Active rows: 148; verified (every tagged test passed, or a manual record where a row has no test): 145; problems: 3
engine log: 246 distinct passing tests, 0 failing
