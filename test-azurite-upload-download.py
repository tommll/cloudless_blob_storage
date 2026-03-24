#!/usr/bin/env python3
"""
Test Azurite upload and download functionality using Python.
This script uses only standard library modules - no additional dependencies needed.
"""

import hashlib
import hmac
import base64
import urllib.request
import urllib.error
from datetime import datetime
from xml.etree import ElementTree as ET
import sys


# Configuration
ACCOUNT_NAME = "devstoreaccount1"
ACCOUNT_KEY = "Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
CONTAINER_NAME = "test-upload-download"
BLOB_NAME = "test-file.txt"
ENDPOINT = "http://127.0.0.1:10000"
TEST_CONTENT = f"Hello from Azurite test! {datetime.now()}"

# Colors
GREEN = '\033[0;32m'
BLUE = '\033[0;34m'
RED = '\033[0;31m'
NC = '\033[0m'


def generate_auth_header(method, url_path, headers, content_length=0):
    """Generate Azure Blob Storage Shared Key authentication header."""
    # Parse headers needed for signature
    x_ms_date = headers.get('x-ms-date', '')
    x_ms_version = headers.get('x-ms-version', '')
    content_type = headers.get('Content-Type', '')

    # Canonicalized headers
    canonical_headers = f"x-ms-date:{x_ms_date}\nx-ms-version:{x_ms_version}"

    # Add blob type if present
    if 'x-ms-blob-type' in headers:
        canonical_headers = f"x-ms-blob-type:{headers['x-ms-blob-type']}\n{canonical_headers}"

    # Canonicalized resource
    canonical_resource = f"/{ACCOUNT_NAME}{url_path}"

    # String to sign
    string_to_sign = f"{method}\n\n\n{content_length}\n\n{content_type}\n\n\n\n\n\n\n{canonical_headers}\n{canonical_resource}"

    # Sign with account key
    key_bytes = base64.b64decode(ACCOUNT_KEY)
    signature = base64.b64encode(
        hmac.new(key_bytes, string_to_sign.encode('utf-8'), hashlib.sha256).digest()
    ).decode('utf-8')

    return f"SharedKey {ACCOUNT_NAME}:{signature}"


def make_request(method, url, headers, data=None):
    """Make HTTP request to Azurite."""
    req = urllib.request.Request(url, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


print("🧪 Testing Azurite upload/download functionality...")
print()

# Step 1: Create container
print(f"{BLUE}Step 1: Creating test container '{CONTAINER_NAME}'...{NC}")
url_path = f"/{CONTAINER_NAME}?restype=container"
url = f"{ENDPOINT}/{ACCOUNT_NAME}{url_path}"
headers = {
    'x-ms-date': datetime.utcnow().strftime('%a, %d %b %Y %H:%M:%S GMT'),
    'x-ms-version': '2021-08-06',
}
headers['Authorization'] = generate_auth_header('PUT', url_path, headers)

status, response = make_request('PUT', url, headers)
if status in (201, 409):  # 201 Created or 409 Already Exists
    print(f"{GREEN}✓ Container created{NC}")
else:
    print(f"  Status: {status}")
    print(f"  Response: {response.decode()}")
print()

# Step 2: Create test file
print(f"{BLUE}Step 2: Creating test content...{NC}")
test_data = TEST_CONTENT.encode('utf-8')
print(f"  Content: {TEST_CONTENT}")
print(f"{GREEN}✓ Test content created{NC}")
print()

# Step 3: Upload blob
print(f"{BLUE}Step 3: Uploading blob to Azurite...{NC}")
url_path = f"/{CONTAINER_NAME}/{BLOB_NAME}"
url = f"{ENDPOINT}/{ACCOUNT_NAME}{url_path}"
headers = {
    'x-ms-date': datetime.utcnow().strftime('%a, %d %b %Y %H:%M:%S GMT'),
    'x-ms-version': '2021-08-06',
    'x-ms-blob-type': 'BlockBlob',
    'Content-Type': 'text/plain',
    'Content-Length': str(len(test_data)),
}
headers['Authorization'] = generate_auth_header('PUT', url_path, headers, len(test_data))

status, response = make_request('PUT', url, headers, test_data)
if status == 201:
    print(f"  HTTP Status: {status}")
    print(f"{GREEN}✓ Blob uploaded{NC}")
else:
    print(f"{RED}✗ Upload failed with status {status}{NC}")
    print(f"  Response: {response.decode()}")
    sys.exit(1)
print()

# Step 4: List blobs
print(f"{BLUE}Step 4: Listing blobs in container...{NC}")
url_path = f"/{CONTAINER_NAME}?restype=container&comp=list"
url = f"{ENDPOINT}/{ACCOUNT_NAME}{url_path}"
headers = {
    'x-ms-date': datetime.utcnow().strftime('%a, %d %b %Y %H:%M:%S GMT'),
    'x-ms-version': '2021-08-06',
}
headers['Authorization'] = generate_auth_header('GET', url_path, headers)

status, response = make_request('GET', url, headers)
if status == 200:
    # Parse XML response
    root = ET.fromstring(response.decode())
    blobs = root.findall('.//{http://schemas.microsoft.com/ado/2007/08/dataservices}Name')
    for blob in blobs:
        print(f"  - {blob.text}")
    print(f"{GREEN}✓ List retrieved{NC}")
else:
    print(f"{RED}✗ List failed with status {status}{NC}")
print()

# Step 5: Download blob
print(f"{BLUE}Step 5: Downloading blob from Azurite...{NC}")
url_path = f"/{CONTAINER_NAME}/{BLOB_NAME}"
url = f"{ENDPOINT}/{ACCOUNT_NAME}{url_path}"
headers = {
    'x-ms-date': datetime.utcnow().strftime('%a, %d %b %Y %H:%M:%S GMT'),
    'x-ms-version': '2021-08-06',
}
headers['Authorization'] = generate_auth_header('GET', url_path, headers)

status, downloaded_data = make_request('GET', url, headers)
if status == 200:
    print(f"{GREEN}✓ Blob downloaded{NC}")
else:
    print(f"{RED}✗ Download failed with status {status}{NC}")
    print(f"  Response: {downloaded_data.decode()}")
    sys.exit(1)
print()

# Step 6: Verify content
print(f"{BLUE}Step 6: Verifying content...{NC}")
downloaded_content = downloaded_data.decode('utf-8')
print(f"  Original:   {TEST_CONTENT}")
print(f"  Downloaded: {downloaded_content}")
print()

if TEST_CONTENT == downloaded_content:
    print(f"{GREEN}✅ SUCCESS! Content matches!{NC}")
else:
    print(f"{RED}❌ FAILED! Content does not match!{NC}")
    sys.exit(1)

print()
print("🎉 All tests passed! Azurite upload/download is working correctly.")
