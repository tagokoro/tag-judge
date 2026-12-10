use std::{env, future::Future, pin::Pin};

use aws_config::BehaviorVersion;
use aws_sdk_s3::{Client, config::Region};

use crate::aws_http::endpoint_http_client;

const DEFAULT_REGION: &str = "ap-northeast-1";
const DEFAULT_BUCKET_NAME: &str = "judge-storage";

pub trait ArtifactStore {
    fn read_source_code<'a>(
        &'a self,
        source_code_key: &'a str,
    ) -> Pin<Box<dyn Future<Output = Result<String, String>> + Send + 'a>>;

    fn read_test_cases<'a>(
        &'a self,
        test_cases_key: &'a str,
    ) -> Pin<Box<dyn Future<Output = Result<String, String>> + Send + 'a>>;
}

#[derive(Debug)]
pub struct S3Storage {
    client: Client,
    bucket: String,
}

#[derive(Debug)]
pub struct S3StorageConfig {
    region: String,
    endpoint_url: Option<String>,
    bucket: String,
}

impl S3StorageConfig {
    pub fn from_env() -> Self {
        let region = env::var("AWS_DEFAULT_REGION").unwrap_or_else(|_| DEFAULT_REGION.to_string());
        let endpoint_url = env::var("AWS_ENDPOINT_URL")
            .ok()
            .filter(|value| !value.trim().is_empty());
        let bucket =
            env::var("JUDGE_STORAGE_BUCKET").unwrap_or_else(|_| DEFAULT_BUCKET_NAME.to_string());

        Self {
            region,
            endpoint_url,
            bucket,
        }
    }
}

impl S3Storage {
    pub async fn connect(storage_config: S3StorageConfig) -> Result<Self, String> {
        let client = match storage_config.endpoint_url {
            Some(endpoint_url) => emulator_client(&storage_config.region, endpoint_url).await?,
            None => aws_client(&storage_config.region).await,
        };

        Ok(Self {
            client,
            bucket: storage_config.bucket,
        })
    }

    async fn read_utf8(&self, key: &str) -> Result<String, String> {
        let response = self
            .client
            .get_object()
            .bucket(&self.bucket)
            .key(key)
            .send()
            .await
            .map_err(|error| format!("failed to fetch s3://{}/{}: {}", self.bucket, key, error))?;

        let body = response.body.collect().await.map_err(|error| {
            format!(
                "failed to read s3://{}/{} body: {}",
                self.bucket, key, error
            )
        })?;

        String::from_utf8(body.into_bytes().to_vec())
            .map_err(|error| format!("s3://{}/{} is not valid UTF-8: {}", self.bucket, key, error))
    }
}

async fn emulator_client(region: &str, endpoint_url: String) -> Result<Client, String> {
    // Credentials come from the default chain (AWS_SHARED_CREDENTIALS_FILE for AWS Emulator).
    // Path-style keeps the bucket out of the host name, which the emulator certificate lacks.
    let sdk_config = aws_config::defaults(BehaviorVersion::latest())
        .region(Region::new(region.to_string()))
        .endpoint_url(endpoint_url)
        .http_client(endpoint_http_client()?)
        .load()
        .await;
    let s3_config = aws_sdk_s3::config::Builder::from(&sdk_config)
        .force_path_style(true)
        .build();

    Ok(Client::from_conf(s3_config))
}

async fn aws_client(region: &str) -> Client {
    let sdk_config = aws_config::defaults(BehaviorVersion::latest())
        .region(Region::new(region.to_string()))
        .load()
        .await;

    Client::new(&sdk_config)
}

impl ArtifactStore for S3Storage {
    fn read_source_code<'a>(
        &'a self,
        source_code_key: &'a str,
    ) -> Pin<Box<dyn Future<Output = Result<String, String>> + Send + 'a>> {
        Box::pin(async move { self.read_utf8(source_code_key).await })
    }

    fn read_test_cases<'a>(
        &'a self,
        test_cases_key: &'a str,
    ) -> Pin<Box<dyn Future<Output = Result<String, String>> + Send + 'a>> {
        Box::pin(async move { self.read_utf8(test_cases_key).await })
    }
}
