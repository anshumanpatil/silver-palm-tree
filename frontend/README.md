# Chart calculator frontend

The frontend is a React application using MUI and SVG.js. For local development,
run the following commands from the `frontend` directory:

```sh
npm ci
npm start
```

Open [http://localhost:5600](http://localhost:5600). Vite proxies `/api`
requests to `http://localhost:8080` by default; start the Go API separately
with MySQL configured as described under "Local MySQL for a terminal-run API"
in the root README. A missing `backend/.env` or `DB_HOST` leaves authentication
disabled; restart the API after configuring it.
To use another API address, set it when starting Vite:

```sh
API_BASE_URL=http://localhost:9394 npm start
```

Run `npm test` for chart mapping tests and `npm run build` for a production build.
From the repository root, set `MYSQL_PASSWORD` to a strong password, then run
`docker compose up --build` to start MySQL, the API,
and an Nginx server for the built frontend. Open
[http://localhost:5600](http://localhost:5600); set `FRONTEND_HOST_PORT` to
change its host port. Nginx forwards `/api/` to the Go service.

Register with an email and password to open the calculator; subsequent visits
use a server-side session. Log out to revoke the current session. Password
recovery is a placeholder and does not send email or change passwords.

Use the city search to choose a location and populate its coordinates and IANA
timezone. Searches are sent to OpenStreetMap's Nominatim service; selecting a
result sends its coordinates to timeapi.io for the timezone lookup. An internet
connection is required for these lookups. Coordinates and timezone can also be
entered manually, including a signed UTC offset. IANA timezones account for
historical timezone changes; the optional DST fields are additional adjustments.

The Full chart response renders a North Indian Lagna chart. Sign numbers run
from 1 (Aries) to 12 (Pisces), and planets are placed by their `rashi` values
relative to the ascendant in `lagna.Lg.rashi`. Individual calculation endpoints
do not include all the information needed for this chart; their JSON responses
remain available below the chart area.
