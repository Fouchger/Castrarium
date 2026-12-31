# Install Castrarium

You need Docker with Docker Compose.

1. Copy the example settings file and open it:

   ```powershell
   Copy-Item .env.example .env
   ```

2. In `.env`, set `CASTRARIUM_APPDATA` to the folder where you want Castrarium to keep its data, and change `POSTGRES_PASSWORD` and the same password inside `CASTRARIUM_DATABASE_URL` (both must match).
3. Start Castrarium:

   ```powershell
   docker compose up -d --build
   ```

4. Open <http://localhost:6969>.

Castrarium does not get access to Docker by default. To use **Settings > Folders** (which recreates the app with new folders) start with both compose files instead: `docker compose -f docker-compose.yml -f docker-compose.folders.yml up -d`, and set `CASTRARIUM_HOST_DIR` in `.env`. Read [Folders and External Folders](Folders.md#before-you-turn-this-on-it-gives-castrarium-access-to-docker) before you run Castrarium on a machine you share or expose to the internet.

Each container keeps its data in `${CASTRARIUM_APPDATA}/<application>`, so you can back up that one folder.

On a Linux server, or in a Proxmox container, there is a one-line installer: see [Production deployment](Production-Deployment.md).

Next: [create the first account](First-Account.md).
