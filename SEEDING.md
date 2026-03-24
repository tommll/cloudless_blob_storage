# Azurite Data Seeding Guide

This directory contains scripts to seed test data to the Azurite blob storage emulator.

## Overview

Two scripts are provided:
- `seed-azurite.sh` - Bash script using Azure CLI
- `seed-azurite.py` - Python script using Azure SDK

Both scripts use the same configuration file format.

## Configuration File

The `seed-data.txt` file defines which files to upload.

### Format

```
container_name|source_file_path|blob_name
```

- **container_name**: The blob container to upload to (created automatically if needed)
- **source_file_path**: Absolute or relative path to the file on your local system
- **blob_name**: Name/path of the blob in the container (can include virtual folders)

### Example

```txt
# Upload documents
documents|/tmp/readme.txt|readme.txt
documents|/tmp/invoice.pdf|invoices/2024/invoice-001.pdf

# Upload images
images|/tmp/logo.png|assets/logo.png
images|/tmp/banner.jpg|marketing/banner-2024.jpg

# Upload data files
data|/tmp/users.csv|exports/users.csv
```

Lines starting with `#` are comments and will be ignored.

## Prerequisites

### For Bash Script (seed-azurite.sh)

1. **Azure CLI** must be installed:
   ```bash
   # macOS
   brew install azure-cli

   # Linux
   curl -sL https://aka.ms/InstallAzureCLIDeb | sudo bash
   ```

2. **Azurite container** must be running:
   ```bash
   docker-compose up -d azurite
   ```

### For Python Script (seed-azurite.py)

1. **Python 3** must be installed

2. **Azure Storage Blob SDK**:
   ```bash
   pip install azure-storage-blob
   # or
   pip3 install azure-storage-blob
   ```

3. **Azurite container** must be running:
   ```bash
   docker-compose up -d azurite
   ```

## Usage

### Using Bash Script

```bash
# Use default config file (seed-data.txt)
./seed-azurite.sh

# Use custom config file
./seed-azurite.sh my-custom-seed-data.txt
```

### Using Python Script

```bash
# Use default config file (seed-data.txt)
python3 seed-azurite.py

# Use custom config file
python3 seed-azurite.py my-custom-seed-data.txt
```

## Example Workflow

1. **Start Azurite**:
   ```bash
   docker-compose up -d azurite
   ```

2. **Create test files**:
   ```bash
   echo "Hello World" > /tmp/test.txt
   echo "Sample data" > /tmp/data.csv
   ```

3. **Edit seed-data.txt**:
   ```txt
   test-container|/tmp/test.txt|test.txt
   data-container|/tmp/data.csv|data/sample.csv
   ```

4. **Run seeding script**:
   ```bash
   ./seed-azurite.sh
   # or
   python3 seed-azurite.py
   ```

5. **Verify**:
   The script will display all uploaded blobs at the end.

## Connection Details

- **Account Name**: `devstoreaccount1`
- **Account Key**: `Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==`
- **Blob Endpoint**: `http://127.0.0.1:10000/devstoreaccount1`

## Proxy Configuration

Both scripts automatically set `NO_PROXY=localhost,127.0.0.1` to bypass any configured HTTP proxy when connecting to Azurite on localhost.

This is necessary because the environment has:
```bash
http_proxy=http://localhost:3128
https_proxy=http://localhost:3128
```

Without `NO_PROXY`, connections to localhost would route through the proxy and fail.

## Troubleshooting

### "Azure CLI not found" (Bash script)

Install Azure CLI or use the Python script instead:
```bash
python3 seed-azurite.py
```

### "azure-storage-blob not installed" (Python script)

Install the package:
```bash
pip install azure-storage-blob
```

### "Azurite container is not running"

Start the container:
```bash
docker-compose up -d azurite
```

### Connection timeout

Make sure `NO_PROXY` is set for localhost:
```bash
export NO_PROXY="localhost,127.0.0.1"
./seed-azurite.sh
```

### Source file not found

- Use absolute paths in the configuration file
- Or ensure relative paths are relative to where you run the script

## Manual Testing with Azure CLI

You can also manually interact with Azurite using Azure CLI:

```bash
# Set environment
export NO_PROXY="localhost,127.0.0.1"
ACCOUNT="devstoreaccount1"
KEY="Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
ENDPOINT="http://127.0.0.1:10000/devstoreaccount1"

# List containers
az storage container list \
  --account-name "$ACCOUNT" \
  --account-key "$KEY" \
  --blob-endpoint "$ENDPOINT"

# List blobs in a container
az storage blob list \
  --container-name "test-container" \
  --account-name "$ACCOUNT" \
  --account-key "$KEY" \
  --blob-endpoint "$ENDPOINT" \
  --output table

# Upload a blob
az storage blob upload \
  --container-name "test-container" \
  --file "/tmp/test.txt" \
  --name "test.txt" \
  --account-name "$ACCOUNT" \
  --account-key "$KEY" \
  --blob-endpoint "$ENDPOINT"

# Download a blob
az storage blob download \
  --container-name "test-container" \
  --name "test.txt" \
  --file "/tmp/downloaded.txt" \
  --account-name "$ACCOUNT" \
  --account-key "$KEY" \
  --blob-endpoint "$ENDPOINT"
```
