# Install Castrarium

You need Docker with Docker Compose.

1. Copy the example settings file and open it:

   ```powershell
   Copy-Item .env.example .env
   ```

2. In `.env`, set `CASTRARIUM_APPDATA` to the folder where you want Castrarium to keep its data, and change the
   passwords.
3. Start Castrarium:

   ```powershell
   docker compose up -d --build
   ```

4. Open <http://localhost:6969>.

Each container keeps its data in `${CASTRARIUM_APPDATA}/<application>`, so you can back up that one folder.

Next: [create the first account](First-Account.md).
