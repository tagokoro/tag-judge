use std::{env, fs::File, io::BufReader};

use aws_smithy_runtime::client::http::hyper_014::HyperClientBuilder;
use aws_smithy_runtime_api::client::http::SharedHttpClient;
use hyper_rustls::HttpsConnectorBuilder;
use rustls::{Certificate, ClientConfig, RootCertStore};

/// HTTP client for an explicit AWS endpoint such as AWS Emulator.
///
/// AWS Emulator serves HTTPS with a self-signed CA that is regenerated on every
/// start, so the CA in `AWS_CA_BUNDLE` is trusted when it is set.
pub fn endpoint_http_client() -> Result<SharedHttpClient, String> {
    let builder = match env::var("AWS_CA_BUNDLE")
        .ok()
        .filter(|path| !path.trim().is_empty())
    {
        Some(path) => HttpsConnectorBuilder::new().with_tls_config(tls_config_with_ca(&path)?),
        None => HttpsConnectorBuilder::new().with_webpki_roots(),
    };
    let https_connector = builder
        .https_or_http()
        .enable_http1()
        .enable_http2()
        .build();

    Ok(HyperClientBuilder::new().build(https_connector))
}

fn tls_config_with_ca(path: &str) -> Result<ClientConfig, String> {
    let file =
        File::open(path).map_err(|error| format!("failed to open CA bundle {path}: {error}"))?;
    let certs = rustls_pemfile::certs(&mut BufReader::new(file))
        .map_err(|error| format!("failed to read CA bundle {path}: {error}"))?;
    if certs.is_empty() {
        return Err(format!("CA bundle {path} contains no certificates"));
    }

    let mut roots = RootCertStore::empty();
    for cert in certs {
        roots
            .add(&Certificate(cert))
            .map_err(|error| format!("invalid certificate in CA bundle {path}: {error}"))?;
    }

    Ok(ClientConfig::builder()
        .with_safe_defaults()
        .with_root_certificates(roots)
        .with_no_client_auth())
}
