# 1. Seed data in Azurite
./seed-azurite.sh

# 2. Run migration (unset proxy first)
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY

cd bucket-migrator
mkdir -p bin
go build -o bin/migrator .

./bin/migrator \
-mode=copy \
-source-config=azure-config.yaml \
-source-bucket=source-bucket \
-dest-config=minio-config.yaml \
-dest-bucket=dest-bucket \
-workers=2
