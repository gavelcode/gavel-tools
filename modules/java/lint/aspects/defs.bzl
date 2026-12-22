load(
    ":java.bzl",
    _java_archtest_submission_aspect = "java_archtest_submission_aspect",
    _java_cpd_submission_aspect = "java_cpd_submission_aspect",
    _java_error_prone_submission_aspect = "java_error_prone_submission_aspect",
    _java_pmd_submission_aspect = "java_pmd_submission_aspect",
    _java_spotbugs_submission_aspect = "java_spotbugs_submission_aspect",
)

java_pmd_submission_aspect = _java_pmd_submission_aspect

java_cpd_submission_aspect = _java_cpd_submission_aspect

java_spotbugs_submission_aspect = _java_spotbugs_submission_aspect

java_error_prone_submission_aspect = _java_error_prone_submission_aspect

java_archtest_submission_aspect = _java_archtest_submission_aspect
