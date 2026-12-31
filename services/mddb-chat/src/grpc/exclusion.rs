//! Documents that must not reach the model provider.
//!
//! What a search finds goes into the prompt, and the provider is usually a
//! service outside the installation. mddbd names the kinds of document (values
//! of the metadata key `kind`) that must stay inside: those of its medical
//! imaging module, unless the operator allowed it with `MDDB_DICOM_EMBED=true`.
//! The list lives in mddbd only, so a kind it adds needs no new mddb-chat.
//!
//! The search excludes them, so that the results are filled with documents
//! that may be used. Each document is checked again, because mddbd indexes
//! metadata after it stores a document.

use std::collections::HashMap;

use super::client::{MddbClient, proto};
use crate::error::AppError;

/// The metadata key that says what a document is.
const KIND: &str = "kind";

impl MddbClient {
    /// The kinds to leave out of a search. An mddbd without the call
    /// (UNIMPLEMENTED) or without the list is older than the module and has no
    /// such documents. Any other failure is an error: the caller must not
    /// search without knowing.
    ///
    /// The answer is kept once it names a kind. An empty one is asked for
    /// again, so an open conversation notices an mddbd that was upgraded.
    pub(super) async fn provider_excluded_kinds(&mut self) -> Result<Vec<String>, AppError> {
        if self.excluded_kinds.is_empty() {
            let request = self.auth_request(proto::ListFeaturesRequest {});
            match self.client.list_features(request).await {
                Ok(response) => {
                    self.excluded_kinds = response.into_inner().provider_excluded_kinds;
                }
                Err(status) if status.code() == tonic::Code::Unimplemented => {}
                Err(status) => return Err(status.into()),
            }
        }
        Ok(self.excluded_kinds.clone())
    }
}

/// The search filter that leaves out documents of these kinds.
pub(super) fn filter(kinds: &[String]) -> HashMap<String, proto::MetaCondition> {
    if kinds.is_empty() {
        return HashMap::new();
    }
    let condition = proto::MetaCondition {
        none_of: kinds.to_vec(),
        ..Default::default()
    };
    HashMap::from([(KIND.to_string(), condition)])
}

/// Whether a document may be sent to the model provider.
pub(super) fn may_leave(document: &proto::Document, excluded_kinds: &[String]) -> bool {
    document
        .meta
        .get(KIND)
        .is_none_or(|kind| !kind.values.iter().any(|v| excluded_kinds.contains(v)))
}

#[cfg(test)]
#[path = "exclusion_tests.rs"]
mod tests;
