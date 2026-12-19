
#!/bin/bash
docker compose -f docker-compose.dev.yml up -d --build --force-recreate
read -n 1 -s -r -p "Press any key to continue..."
echo # Moves the cursor to a new line afterward
docker compose -f docker-compose.dev.yml down
