#!/usr/bin/env python3
"""
Test Azurite upload and download functionality using Azure Storage SDK.
Prerequisites: pip install azure-storage-blob
"""

from azure.storage.blob import BlobServiceClient
from datetime import datetime
import sys

# Configuration
CONNECTION_STRING = (
    'DefaultEndpointsProtocol=http;'
    'AccountName=devstoreaccount1;'
    'AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;'
    'BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;'
)
CONTAINER_NAME = 'test-upload-download'
BLOB_NAME = 'test-file.txt'

# Colors
GREEN = '\033[0;32m'
BLUE = '\033[0;34m'
RED = '\033[0;31m'
NC = '\033[0m'


def main():
    test_content = f'Hello from Azurite test! {datetime.now()}'

    print('🧪 Testing Azurite upload/download functionality...')
    print()

    try:
        # Create client
        print(f'{BLUE}Step 1: Connecting to Azurite...{NC}')
        blob_service_client = BlobServiceClient.from_connection_string(CONNECTION_STRING)
        print(f'{GREEN}✓ Connected{NC}')
        print()

        # Create container
        print(f'{BLUE}Step 2: Creating test container "{CONTAINER_NAME}"...{NC}')
        try:
            container_client = blob_service_client.create_container(CONTAINER_NAME)
            print(f'{GREEN}✓ Container created{NC}')
        except Exception as e:
            if 'ContainerAlreadyExists' in str(e):
                print('  (container already exists)')
                container_client = blob_service_client.get_container_client(CONTAINER_NAME)
                print(f'{GREEN}✓ Using existing container{NC}')
            else:
                raise
        print()

        # Upload blob
        print(f'{BLUE}Step 3: Uploading blob "{BLOB_NAME}"...{NC}')
        blob_client = blob_service_client.get_blob_client(
            container=CONTAINER_NAME, blob=BLOB_NAME
        )
        blob_client.upload_blob(test_content, overwrite=True)
        print(f'  Content: {test_content}')
        print(f'{GREEN}✓ Blob uploaded{NC}')
        print()

        # List blobs
        print(f'{BLUE}Step 4: Listing blobs in container...{NC}')
        blob_list = container_client.list_blobs()
        for blob in blob_list:
            print(f'  - {blob.name} ({blob.size} bytes)')
        print(f'{GREEN}✓ List retrieved{NC}')
        print()

        # Download blob
        print(f'{BLUE}Step 5: Downloading blob...{NC}')
        download_stream = blob_client.download_blob()
        downloaded_content = download_stream.readall().decode('utf-8')
        print(f'{GREEN}✓ Blob downloaded{NC}')
        print()

        # Verify content
        print(f'{BLUE}Step 6: Verifying content...{NC}')
        print(f'  Original:   {test_content}')
        print(f'  Downloaded: {downloaded_content}')
        print()

        if test_content == downloaded_content:
            print(f'{GREEN}✅ SUCCESS! Content matches!{NC}')
            print()
            print('🎉 All tests passed! Azurite upload/download is working correctly.')
            return 0
        else:
            print(f'{RED}❌ FAILED! Content does not match!{NC}')
            return 1

    except Exception as e:
        print(f'{RED}❌ Error: {e}{NC}')
        return 1


if __name__ == '__main__':
    sys.exit(main())
