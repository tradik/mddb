use tonic::metadata::MetadataValue;
use tonic::transport::Channel;

use crate::config::MddbConfig;
use crate::error::AppError;
use crate::grpc::exclusion;

pub mod proto {
    tonic::include_proto!("mddb");
}

#[derive(Clone)]
pub struct MddbClient {
    pub(super) client: proto::mddb_client::MddbClient<Channel>,
    config: MddbConfig,
    auth_token: Option<String>,
    /// Per-collection config (RAG-001 retrieval profile, RAG-002 response
    /// prompt). One lookup serves both. A cached `None` means the collection
    /// has no config, which is worth remembering too — otherwise every search
    /// on an unconfigured collection asks again.
    config_cache: std::collections::HashMap<String, Option<proto::CollectionConfigProto>>,
    /// The kinds of document mddbd wants kept from a model provider, once it
    /// has named any (see `exclusion.rs`).
    pub(super) excluded_kinds: Vec<String>,
}

impl MddbClient {
    pub async fn connect(config: MddbConfig) -> Result<Self, AppError> {
        let client = proto::mddb_client::MddbClient::connect(config.grpc_addr.clone())
            .await
            .map_err(|e| AppError::Internal(format!("failed to connect to mddbd: {e}")))?;

        let mut this = Self {
            client,
            config,
            auth_token: None,
            config_cache: std::collections::HashMap::new(),
            excluded_kinds: Vec::new(),
        };

        this.login().await?;

        Ok(this)
    }

    /// Login to mddbd HTTP API and get JWT token
    async fn login(&mut self) -> Result<(), AppError> {
        if self.config.auth_username.is_empty() {
            return Ok(());
        }

        // `[mddb] http_url`, or derived from a grpc_addr on the default port.
        // Config::load already refused a configuration where neither works;
        // a config built in code gets the same message here.
        let http_url = self.config.http_base().map_err(AppError::Internal)?;
        let login_url = format!("{http_url}/v1/auth/login");

        let resp = reqwest::Client::new()
            .post(&login_url)
            .json(&serde_json::json!({
                "username": self.config.auth_username,
                "password": self.config.auth_password,
            }))
            .send()
            .await
            .map_err(|e| AppError::Internal(format!("mddbd login failed: {e}")))?;

        if !resp.status().is_success() {
            let body = resp.text().await.unwrap_or_default();
            return Err(AppError::Internal(format!("mddbd login failed: {body}")));
        }

        #[derive(serde::Deserialize)]
        struct LoginResp {
            token: String,
        }

        let login: LoginResp = resp
            .json()
            .await
            .map_err(|e| AppError::Internal(format!("mddbd login parse error: {e}")))?;

        self.auth_token = Some(login.token);
        tracing::info!("authenticated with mddbd");

        Ok(())
    }

    /// Create a tonic request with auth metadata
    pub(super) fn auth_request<T>(&self, inner: T) -> tonic::Request<T> {
        let mut req = tonic::Request::new(inner);
        if let Some(token) = &self.auth_token
            && let Ok(val) =
                format!("Bearer {}", token).parse::<MetadataValue<tonic::metadata::Ascii>>()
        {
            req.metadata_mut().insert("authorization", val);
        }
        req
    }

    /// Search documents using hybrid search (FTS + vector)
    async fn hybrid_search(
        &mut self,
        query: &str,
        collection: &str,
        top_k: u32,
        excluded_kinds: &[String],
    ) -> Result<Vec<SearchResult>, AppError> {
        let request = proto::HybridSearchRequest {
            collection: collection.to_string(),
            query: query.to_string(),
            top_k: top_k as i32,
            include_content: true,
            filter: exclusion::filter(excluded_kinds),
            ..Default::default()
        };

        let response = self
            .client
            .hybrid_search(self.auth_request(request))
            .await
            .map_err(AppError::GrpcError)?;

        let results = response
            .into_inner()
            .results
            .into_iter()
            .filter_map(|r| {
                let doc = r
                    .document
                    .filter(|d| exclusion::may_leave(d, excluded_kinds))?;
                Some(SearchResult {
                    key: doc.key,
                    content: doc.content_md,
                    score: r.combined_score as f32,
                })
            })
            .collect();

        Ok(results)
    }

    /// Search documents using full-text search
    async fn fts_search(
        &mut self,
        query: &str,
        collection: &str,
        top_k: u32,
        excluded_kinds: &[String],
    ) -> Result<Vec<SearchResult>, AppError> {
        let request = proto::FtsRequest {
            collection: collection.to_string(),
            query: query.to_string(),
            limit: top_k as i32,
            filter: exclusion::filter(excluded_kinds),
            ..Default::default()
        };

        let response = self
            .client
            .fts(self.auth_request(request))
            .await
            .map_err(AppError::GrpcError)?;

        let results = response
            .into_inner()
            .results
            .into_iter()
            .filter_map(|r| {
                let doc = r
                    .document
                    .filter(|d| exclusion::may_leave(d, excluded_kinds))?;
                Some(SearchResult {
                    key: doc.key,
                    content: doc.content_md,
                    score: r.score as f32,
                })
            })
            .collect();

        Ok(results)
    }

    /// Search documents using vector/semantic search
    async fn vector_search(
        &mut self,
        query: &str,
        collection: &str,
        top_k: u32,
        excluded_kinds: &[String],
    ) -> Result<Vec<SearchResult>, AppError> {
        let request = proto::VectorSearchRequest {
            query: query.to_string(),
            collection: collection.to_string(),
            top_k: top_k as i32,
            include_content: true,
            filter: exclusion::filter(excluded_kinds),
            ..Default::default()
        };

        let response = self
            .client
            .vector_search(self.auth_request(request))
            .await
            .map_err(AppError::GrpcError)?;

        let results = response
            .into_inner()
            .results
            .into_iter()
            .filter_map(|r| {
                let doc = r
                    .document
                    .filter(|d| exclusion::may_leave(d, excluded_kinds))?;
                Some(SearchResult {
                    key: doc.key,
                    content: doc.content_md,
                    score: r.score,
                })
            })
            .collect();

        Ok(results)
    }

    /// Fetch a collection's config, caching the answer.
    ///
    /// RAG-001 and RAG-002 both put settings next to the data so every client
    /// does not have to carry them; one lookup serves both. Cached per
    /// collection: config changes when an operator edits it, not per request,
    /// and asking on every search would double the round trips for values that
    /// almost never move.
    ///
    /// A failure here is not an error worth surfacing — the caller still has
    /// the TOML and the built-in defaults, and a chat that stops answering
    /// because a config lookup failed is worse than one using its own numbers.
    async fn collection_config(
        &mut self,
        collection: &str,
    ) -> Option<proto::CollectionConfigProto> {
        if let Some(cached) = self.config_cache.get(collection) {
            return cached.clone();
        }

        let request = self.auth_request(proto::GetCollectionConfigRequest {
            collection: collection.to_string(),
        });
        let config = match self.client.get_collection_config(request).await {
            Ok(response) => response.into_inner().config,
            Err(e) => {
                tracing::debug!("collection config lookup failed for {collection}: {e}");
                None
            }
        };

        self.config_cache
            .insert(collection.to_string(), config.clone());
        config
    }

    /// The collection's answer-formatting instruction (RAG-002), empty when it
    /// has none.
    pub async fn response_prompt(&mut self, collection: &str) -> String {
        self.collection_config(collection)
            .await
            .map(|c| c.response_prompt)
            .unwrap_or_default()
    }

    /// Search using the configured search type.
    ///
    /// Precedence, matching the server's own rule: an explicit TOML setting
    /// wins, then the collection's retrieval profile, then the built-in
    /// default.
    pub async fn search(
        &mut self,
        query: &str,
        collection: &str,
    ) -> Result<Vec<SearchResult>, AppError> {
        let profile = if self.config.search_top_k.is_none() || self.config.search_type.is_none() {
            self.collection_config(collection)
                .await
                .and_then(|c| c.retrieval)
        } else {
            None
        };

        let top_k = self.config.search_top_k.unwrap_or_else(|| {
            profile
                .as_ref()
                .map(|p| p.top_k)
                .filter(|k| *k > 0)
                .map(|k| k as u32)
                .unwrap_or(crate::config::FALLBACK_SEARCH_TOP_K)
        });

        let search_type = self.config.search_type.clone().unwrap_or_else(|| {
            profile
                .as_ref()
                .map(|p| p.default_search_type.clone())
                .filter(|t| !t.is_empty())
                .unwrap_or_else(|| crate::config::FALLBACK_SEARCH_TYPE.to_string())
        });

        // What is found goes to the model, so the search leaves out what mddbd
        // says must not. Without that answer there is no search.
        let excluded = self.provider_excluded_kinds().await?;

        match search_type.as_str() {
            "hybrid" => {
                self.hybrid_search(query, collection, top_k, &excluded)
                    .await
            }
            "vector" => {
                self.vector_search(query, collection, top_k, &excluded)
                    .await
            }
            "fts" => self.fts_search(query, collection, top_k, &excluded).await,
            other => Err(AppError::Internal(format!("unknown search type: {other}"))),
        }
    }
}

#[derive(Debug, Clone)]
pub struct SearchResult {
    pub key: String,
    pub content: String,
    pub score: f32,
}

#[cfg(test)]
#[path = "client_tests.rs"]
mod tests;
