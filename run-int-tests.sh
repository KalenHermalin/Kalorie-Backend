
#!/bin/bash

# 1. Start the clean test database
docker compose -f docker-compose.test.yml up -d --wait test-db

# 2. Run the tests
# Runs every package. internal/store runs TestMain (migrations) against the test DB;
# the service and handler tests use fakes and don't need it.
TEST_DB_URL="postgres://kalen_test:password123@localhost:5433/nutrikal_test?sslmode=disable&timezone=UTC" \
go test -count=1 ./...

# 3. Shutdown after finishing
docker compose -f docker-compose.test.yml down
