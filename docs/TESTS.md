| Test | Rule |
| [TestILike_ConditionShape](../tests/mem_extra_test.go) | rule |
| [TestMemConformance](../tests/mem_conformance_test.go) | rule |
| [TestMemExtra](../tests/mem_extra_test.go) | rule |
| [TestMem_LargeIntegersCompareExactly](../tests/mem_extra_test.go) | rule |
| [TestMem_RollbackDiscards](../tests/mem_extra_test.go) | rule |
| [TestMem_UpdateWritesColumnAbsentFromInsert](../tests/mem_extra_test.go) | rule |
| [TestScanAny_BlobFromString](../tests/mem_extra_test.go) | rule |
| [TestScanAny_NilBlob](../tests/mem_extra_test.go) | rule |
| [TestMem_ConcurrentCompileExec](../tests/mem_plan_test.go) | rule |
| [TestMem_ExecRejectsForeignPlan](../tests/mem_plan_test.go) | rule |
| [TestMem_ExecRunsThePlanItIsGiven](../tests/mem_plan_test.go) | rule |
| [TestMockExecutorAndCompiler](../tests/mock_extra_test.go) | rule |
| [TestEmbeddingModelExtra](../tests/model_test.go) | rule |
| [TestWidgetModelExtra](../tests/model_test.go) | rule |
| [TestDuplicate_IsRecognisedDirectlyAndWhenWrapped](../tests/result_test.go) | rule |
| [TestDuplicate_KeepsTheDriversMessage](../tests/result_test.go) | rule |
| [TestDuplicate_OtherErrorsAreNotDuplicates](../tests/result_test.go) | rule |
| [TestMockExecutor_ReportsZeroRowsUnlessTold](../tests/result_test.go) | rule |
| [TestResult_AffectedReportsItsCount](../tests/result_test.go) | rule |
| [TestConditions](../tests/storage_helpers_test.go) | rule |
| [TestErrors](../tests/storage_helpers_test.go) | rule |
| [TestColumns_FollowSchemaOrder](../tests/storage_helpers_test.go) | Returns column names in the exact order of the model schema. |
| [TestOrder](../tests/storage_helpers_test.go) | rule |
| [TestScanAny](../tests/storage_helpers_test.go) | rule |
| [TestTextSearch_RewriteFromStoredRow](../tests/text_search_test.go) | Rewrites a row's text_search from its stored values, in search form. |
| [TestTextSearch_RewriteOnlyMatchingRows](../tests/text_search_test.go) | Rows that do not match the conditions keep their text_search. |
| [TestTextSearch_RewriteMixesNewValuesWithStoredOnes](../tests/text_search_test.go) | Fields being updated use the new value, the others the stored one. |
| [TestCheckConditionValues](../tests/condition_values_test.go) | A value that mem or the browser database cannot compare is an error naming the column, never "no rows". |
