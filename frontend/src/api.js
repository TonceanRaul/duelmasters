// Tiny API client for the Duel Masters MVP backend.
// REST is used for commands; a WebSocket pushes live state updates.

const HTTP_BASE =
  import.meta.env.VITE_API_BASE || "http://localhost:8080";
const WS_BASE = HTTP_BASE.replace(/^http/, "ws");

async function request(path, options = {}) {
  const res = await fetch(`${HTTP_BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `request failed (${res.status})`);
  }
  return data;
}

export function createGame(name) {
  return request("/games", {
    method: "POST",
    body: JSON.stringify({ name }),
  });
}

export function joinGame(gameId, name) {
  return request(`/games/${gameId}/join`, {
    method: "POST",
    body: JSON.stringify({ name }),
  });
}

export function getGame(gameId) {
  return request(`/games/${gameId}`);
}

export function sendCommand(gameId, type, playerId, payload = {}) {
  return request(`/games/${gameId}/commands`, {
    method: "POST",
    body: JSON.stringify({ type, playerId, payload }),
  });
}

// connectWS opens a websocket for a game and invokes onState with each state
// snapshot pushed by the server. Returns a close function.
export function connectWS(gameId, onState) {
  const ws = new WebSocket(`${WS_BASE}/games/${gameId}/ws`);
  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data);
      if (msg.type === "state") {
        onState({ state: msg.state, log: msg.log });
      }
    } catch {
      /* ignore malformed messages */
    }
  };
  return () => ws.close();
}
