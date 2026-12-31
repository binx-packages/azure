// The same work as ../speed.bx, with Microsoft's own library for Rust. It has no signing
// with an account's key: those lines are missing.
use azure_core::error::ErrorKind;
use azure_core::http::Url;
use azure_storage_blob::BlobContainerClient;
use azure_storage_blob::models::{BlobClientDownloadOptions, BlobClientUploadOptions};
use futures::StreamExt;
use std::num::NonZero;
use std::time::Instant;

const BIG: usize = 67_108_864;

fn report(what: &str, started: Instant, count: usize, answer: usize) {
    let us = started.elapsed().as_nanos() as f64 / count as f64 / 1000.0;
    println!("{what}|Rust|{us:.4}|{answer}");
}

async fn size_of(menus: &BlobContainerClient) -> usize {
    let r = menus.blob_client("small").download(None).await.unwrap();
    r.body.collect().await.unwrap().len()
}

#[tokio::main]
async fn main() {
    let port = std::env::var("BENCH_PORT").unwrap();
    let address = format!("http://127.0.0.1:{port}/montrealshop/menus?sv=2025-11-05&sr=c&sp=rwl&sig=x");
    let menus = std::sync::Arc::new(BlobContainerClient::new(Url::parse(&address).unwrap(), None, None).unwrap());
    size_of(&menus).await;

    let (at, mut n) = (Instant::now(), 0);
    for _ in 0..5_000 {
        n += size_of(&menus).await;
    }
    report("a small blob", at, 5_000, n);

    let (at, mut n) = (Instant::now(), 0);
    for _ in 0..5_000 {
        let e = menus.blob_client("gone").download(None).await.err().unwrap();
        if let ErrorKind::HttpResponse { error_code: Some(code), .. } = e.kind() {
            n += (code == "BlobNotFound") as usize;
        }
    }
    report("a call that fails (404)", at, 5_000, n);

    let (at, mut n) = (Instant::now(), 0);
    for _ in 0..100 {
        let mut pages = menus.list_blobs(None).unwrap().into_pages();
        let page = pages.next().await.unwrap().unwrap().into_model().unwrap();
        n += page.blob_items.len() + page.blob_items[999].properties.as_ref().unwrap().content_length.unwrap() as usize;
    }
    report("a list of 1,000 blobs", at, 100, n);

    let at = Instant::now();
    let mut tasks = Vec::new();
    for _ in 0..32 {
        let menus = menus.clone();
        tasks.push(tokio::spawn(async move {
            let mut n = 0;
            for _ in 0..1_000 {
                n += size_of(&menus).await;
            }
            n
        }));
    }
    let mut n = 0;
    for t in tasks {
        n += t.await.unwrap();
    }
    report("a small blob, 32 at a time", at, 32_000, n);

    let data = azure_core::Bytes::from(vec![b'a'; BIG]);
    let at = Instant::now();
    for _ in 0..5 {
        let options = BlobClientUploadOptions { parallel: NonZero::new(4), partition_size: NonZero::new(8_388_608), ..Default::default() };
        menus.blob_client("big").upload(data.clone().into(), Some(options)).await.unwrap();
    }
    report("64 MB up, no checksum", at, 5, 5);

    let (at, mut n) = (Instant::now(), 0);
    for _ in 0..5 {
        let options = BlobClientDownloadOptions { parallel: NonZero::new(4), partition_size: NonZero::new(8_388_608), ..Default::default() };
        let mut into = vec![0u8; BIG];
        n += menus.blob_client("big").download_into(&mut into, Some(options)).await.unwrap().len;
    }
    report("64 MB down", at, 5, n);
}
