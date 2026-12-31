use tonic::Code;

use crate::error::AppError;
use crate::grpc::client::MddbClient;
use crate::grpc::testing::{FakeFeatures, FakeMddbd};

const KINDS: [&str; 2] = ["dicomStudy", "dicomFinding"];

fn keys(hits: Vec<crate::grpc::client::SearchResult>) -> Vec<String> {
    hits.into_iter().map(|h| h.key).collect()
}

#[tokio::test]
async fn every_search_leaves_out_what_mddbd_keeps_from_providers() {
    let fake = FakeMddbd::start().await;
    fake.exclude_kinds(&KINDS);
    // The second hit is a document whose metadata mddbd has not indexed yet.
    fake.set_hits(&[("guide", "text", 0.9), ("finding", "a patient", 0.8)]);
    fake.set_kind("finding", "dicomFinding");

    for (search_type, method) in [
        ("hybrid", "HybridSearch"),
        ("vector", "VectorSearch"),
        ("fts", "FTS"),
    ] {
        let mut config = fake.config();
        config.search_type = Some(search_type.to_string());
        let mut client = MddbClient::connect(config).await.expect("connect");

        let hits = client.search("q", "docs").await.expect("search");

        assert_eq!(keys(hits), ["guide"], "{search_type}");
        let call = fake.calls().pop().expect("a call");
        assert_eq!(call.method, method);
        assert!(call.request.contains("\"kind\": MetaCondition"), "{call:?}");
        assert!(
            call.request
                .contains("none_of: [\"dicomStudy\", \"dicomFinding\"]"),
            "{call:?}"
        );
    }
}

#[tokio::test]
async fn an_operator_who_allows_it_and_an_older_mddbd_exclude_nothing() {
    let fake = FakeMddbd::start().await;
    fake.set_hits(&[("guide", "text", 0.9), ("finding", "a patient", 0.8)]);
    fake.set_kind("finding", "dicomFinding");
    let mut client = fake.client().await;

    for allowed_by_operator in [false, true] {
        if allowed_by_operator {
            fake.exclude_kinds(&[]);
        }
        let hits = client.search("q", "docs").await.expect("search");

        assert_eq!(keys(hits), ["guide", "finding"]);
        let call = fake.calls().pop().expect("a call");
        assert!(!call.request.contains("none_of"), "{call:?}");
    }

    // The same conversation, after mddbd was upgraded or its setting changed.
    fake.exclude_kinds(&KINDS);
    let hits = client.search("q", "docs").await.expect("search");
    assert_eq!(keys(hits), ["guide"]);

    // Known now, and not asked for again.
    let asked = fake.count("ListFeatures");
    client.search("q", "docs").await.expect("search");
    assert_eq!(fake.count("ListFeatures"), asked);
}

#[tokio::test]
async fn without_an_answer_there_is_no_search() {
    let fake = FakeMddbd::start().await;
    fake.set_features(FakeFeatures::Failing(Code::Unavailable));
    let mut client = fake.client().await;

    let err = client.search("q", "docs").await.expect_err("an error");

    assert!(matches!(err, AppError::GrpcError(_)), "got {err}");
    assert_eq!(fake.count("HybridSearch"), 0);
}
