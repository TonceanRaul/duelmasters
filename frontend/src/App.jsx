import { useCallback, useEffect, useState } from "react";
import * as api from "./api";
import Card from "./components/Card";
import "./App.css";

export default function App() {
  const [session, setSession] = useState(null); // { gameId, playerId, hotSeat }
  const [game, setGame] = useState(null); // { state, log }
  const [error, setError] = useState("");

  // Subscribe to live state updates over the websocket.
  useEffect(() => {
    if (!session) return;
    const close = api.connectWS(session.gameId, (snap) => setGame(snap));
    return close;
  }, [session]);

  const refresh = useCallback(async (gameId) => {
    try {
      const snap = await api.getGame(gameId);
      setGame(snap);
    } catch (e) {
      setError(e.message);
    }
  }, []);

  if (!session) {
    return <Lobby onStart={setSession} setError={setError} error={error} />;
  }

  if (!game) {
    return <div className="screen">Loading game…</div>;
  }

  return (
    <GameView
      session={session}
      game={game}
      setGame={setGame}
      error={error}
      setError={setError}
      onLeave={() => {
        setSession(null);
        setGame(null);
      }}
      refresh={refresh}
    />
  );
}

function Lobby({ onStart, setError, error }) {
  const [name, setName] = useState("Player");
  const [joinId, setJoinId] = useState("");

  const quickHotSeat = async () => {
    try {
      const created = await api.createGame("Player 1");
      await api.joinGame(created.gameId, "Player 2");
      onStart({ gameId: created.gameId, playerId: "player1", hotSeat: true });
    } catch (e) {
      setError(e.message);
    }
  };

  const create = async () => {
    try {
      const created = await api.createGame(name);
      onStart({ gameId: created.gameId, playerId: created.playerId, hotSeat: false });
    } catch (e) {
      setError(e.message);
    }
  };

  const join = async () => {
    try {
      const joined = await api.joinGame(joinId.trim(), name);
      onStart({ gameId: joinId.trim(), playerId: joined.playerId, hotSeat: false });
    } catch (e) {
      setError(e.message);
    }
  };

  return (
    <div className="screen lobby">
      <h1>Duel Masters — MVP</h1>
      {error && <div className="banner error">{error}</div>}

      <div className="lobby-card">
        <h2>Quick play (hot-seat)</h2>
        <p>Play both players in this single window — easiest way to try the game.</p>
        <button className="primary" onClick={quickHotSeat}>
          Start hot-seat game
        </button>
      </div>

      <div className="lobby-card">
        <h2>Online 1v1</h2>
        <label>
          Display name
          <input value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <button onClick={create}>Create game (you are player1)</button>
        <div className="divider">or</div>
        <label>
          Game id
          <input
            value={joinId}
            placeholder="game-1"
            onChange={(e) => setJoinId(e.target.value)}
          />
        </label>
        <button onClick={join}>Join game (you are player2)</button>
      </div>
    </div>
  );
}

function GameView({ session, game, setGame, error, setError, onLeave }) {
  const [drag, setDrag] = useState(null); // { card, ownerPid }
  const [attackingId, setAttackingId] = useState(null); // attacker creature id mid-target-selection
  const [preview, setPreview] = useState(null); // a single card shown enlarged
  const [graveOpen, setGraveOpen] = useState(null); // pid whose graveyard list is open
  const state = game.state;
  if (!state || !state.playerOrder) {
    return <div className="screen">Loading game…</div>;
  }
  const pending = state.pendingAttack;

  // The "actor" is the player who must act right now: normally the player whose
  // turn it is, but the defender while an attack awaits a block decision.
  const actor =
    pending && !pending.blocked ? pending.defenderPlayer : state.currentTurn;

  const myTurn = session.hotSeat || session.playerId === actor;

  // The command endpoint responds with { events, state: { state, log } }.
  const applyResponse = (res) => {
    if (res && res.state && res.state.state) {
      setGame({ state: res.state.state, log: res.state.log || game.log });
    }
  };

  const run = async (type, payload = {}, asPlayerId = actor) => {
    setError("");
    try {
      const res = await api.sendCommand(session.gameId, type, asPlayerId, payload);
      applyResponse(res);
    } catch (e) {
      setError(e.message);
    }
  };

  // Defender responds to an attack: blockerId set = block, "" = don't block.
  const respond = (blockerId) =>
    run("DeclareBlocker", { blockerId }, pending.defenderPlayer);

  // Attacker picks a target (creature id, or "" for the opponent player).
  const chooseTarget = (targetId) => {
    if (!attackingId) return;
    run("DeclareAttack", { attackerId: attackingId, targetId }, state.currentTurn);
    setAttackingId(null);
  };

  const bottomPid = session.hotSeat ? "player1" : session.playerId;
  const topPid = state.playerOrder.find((p) => p !== bottomPid) || "player2";

  const finished = state.status === "finished";

  return (
    <div className="game">
      <header className="topbar">
        <div>
          <strong>Game {state.id}</strong>{" "}
          <span className="muted">({session.hotSeat ? "hot-seat" : `you are ${session.playerId}`})</span>
        </div>
        <div className="turn-info">
          {finished ? (
            <span className="win-banner">
              🏆 {nameOf(state, state.winnerId)} wins!
            </span>
          ) : (
            <>
              Turn {state.turnNumber} —{" "}
              <strong>{nameOf(state, state.currentTurn)}</strong> to act
              {pending && !pending.blocked && (
                <span className="alert"> · {nameOf(state, pending.defenderPlayer)} must respond to an attack!</span>
              )}
            </>
          )}
        </div>
        <button onClick={onLeave}>Leave</button>
      </header>

      {error && <div className="banner error">{error}</div>}

      <PlayerBoard
        state={state}
        pid={topPid}
        isActor={actor === topPid && myTurn}
        isTop
        run={run}
        respond={respond}
        pending={pending}
        drag={drag}
        setDrag={setDrag}
        attackingId={attackingId}
        setAttackingId={setAttackingId}
        chooseTarget={chooseTarget}
        onPreview={setPreview}
        onOpenGrave={setGraveOpen}
      />

      <div className="midline">
        {attackingId && !pending && (
          <div className="pending">
            Select a target for {labelCreature(state, state.currentTurn, attackingId)} —
            click the opponent, or one of their tapped creatures.{" "}
            <button onClick={() => setAttackingId(null)}>Cancel</button>
          </div>
        )}
        {pending && (
          <div className="pending">
            ⚔️ {labelCreature(state, pending.attackerPlayer, pending.attackerId)} is attacking{" "}
            {pending.targetId
              ? labelCreature(state, pending.defenderPlayer, pending.targetId)
              : nameOf(state, pending.defenderPlayer)}
            {" — "}
            {nameOf(state, pending.defenderPlayer)} may block or take it.
          </div>
        )}
      </div>

      <PlayerBoard
        state={state}
        pid={bottomPid}
        isActor={actor === bottomPid && myTurn}
        isTop={false}
        run={run}
        respond={respond}
        pending={pending}
        drag={drag}
        setDrag={setDrag}
        attackingId={attackingId}
        setAttackingId={setAttackingId}
        chooseTarget={chooseTarget}
        onPreview={setPreview}
        onOpenGrave={setGraveOpen}
      />

      {graveOpen && state.players[graveOpen] && (
        <GraveList
          player={state.players[graveOpen]}
          onPreview={setPreview}
          onClose={() => setGraveOpen(null)}
        />
      )}
      {preview && <CardPreview card={preview} onClose={() => setPreview(null)} />}
    </div>
  );
}

function PlayerBoard({
  state,
  pid,
  isActor,
  isTop,
  run,
  respond,
  pending,
  drag,
  setDrag,
  attackingId,
  setAttackingId,
  chooseTarget,
  onPreview,
  onOpenGrave,
}) {
  const p = state.players[pid];
  if (!p) return null;
  // Right-click any card to enlarge it.
  const preview = (c) => (e) => {
    e.preventDefault();
    onPreview(c);
  };
  const availableMana = (p.mana || []).filter((c) => !c.tapped).length;
  const isCurrentTurn = state.currentTurn === pid;
  const defending = pending && !pending.blocked && pending.defenderPlayer === pid;
  const normalTurn = isActor && !pending && isCurrentTurn;
  // This board belongs to the opponent of the attacking player and can be
  // targeted while the current player is choosing an attack target.
  const targetable = !!attackingId && !pending && !isCurrentTurn;
  const hasAbility = (c, name) =>
    (c.abilities || []).includes(name) ||
    (c.granted || []).some((g) => g.ability === name);
  const hasBlocker = (c) => hasAbility(c, "Blocker");
  // The attacking creature (on the current player's board) and whether it can
  // attack untapped creatures.
  const attacker =
    attackingId &&
    (state.players[state.currentTurn]?.battle || []).find(
      (x) => x.instanceId === attackingId
    );
  const attackerHitsUntapped = !!attacker && hasAbility(attacker, "AttackUntapped");
  // A creature is a legal attack target only if it is tapped (unless the
  // attacker can hit untapped creatures).
  const canTarget = (c) => targetable && (c.tapped || attackerHitsUntapped);

  // A card being dragged that belongs to this player's hand.
  const dragMine = drag && drag.ownerPid === pid ? drag.card : null;
  const phase = p.turnPhase || 0;
  // Strict turn order: charge mana (phase 0) -> summon (<=1) -> spells -> attack.
  const canDropMana = !!dragMine && normalTurn && !p.hasCharged && phase <= 0;
  const canDropBattle =
    !!dragMine &&
    normalTurn &&
    dragMine.type === "Creature" &&
    phase <= 1 &&
    canAffordCard(dragMine, p.mana || []);

  const onManaDrop = (e) => {
    e.preventDefault();
    if (canDropMana) run("ChargeMana", { cardId: dragMine.instanceId }, pid);
    setDrag(null);
  };
  const onBattleDrop = (e) => {
    e.preventDefault();
    if (canDropBattle) run("PlayCreature", { cardId: dragMine.instanceId }, pid);
    setDrag(null);
  };

  return (
    <div
      className={`board ${isCurrentTurn ? "active-turn" : ""} ${isTop ? "top" : "bottom"} ${
        targetable ? "targetable" : ""
      } ${defending ? "defending" : ""}`}
    >
      <div className="board-header">
        <span className="pname">{p.name}</span>
        <span className="stat">Deck {p.deck.length}</span>
        <span className="stat">Hand {p.hand.length}</span>
        <span className="stat">Shields {p.shields.length}</span>
        <span className="stat">Mana {availableMana}/{p.mana.length}</span>
        <span className="stat">Grave {p.graveyard.length}</span>
        {isCurrentTurn && state.status === "active" && (
          <span className="stat phase">Phase: {phaseLabel(phase)}</span>
        )}
        {normalTurn && (
          <span className="controls">
            <button className="primary" onClick={() => run("EndTurn", {}, pid)}>
              End turn
            </button>
          </span>
        )}
        {defending && (
          <span className="controls">
            <button className="danger" onClick={() => respond("")}>
              Don&apos;t block
            </button>
          </span>
        )}
        {targetable && (
          <span className="controls">
            <button className="danger" onClick={() => chooseTarget("")}>
              ⚔️ Attack {p.name} directly
            </button>
          </span>
        )}
      </div>

      <Zone label="Shields">
        {p.shields.map((c) => (
          <Card key={c.instanceId} card={c} faceDown />
        ))}
      </Zone>

      <Zone
        label="Battle zone"
        droppable={canDropBattle}
        hint={dragMine && normalTurn && dragMine.type === "Creature" ? "Drop to summon" : ""}
        onDragOver={canDropBattle ? (e) => e.preventDefault() : undefined}
        onDrop={dragMine ? onBattleDrop : undefined}
      >
        {p.battle.map((c) => {
          const canAttack = normalTurn && !c.tapped && !c.summoningSick;
          const isSelected = attackingId === c.instanceId;
          const canBlock = defending && hasBlocker(c) && !c.tapped;
          return (
            <Card key={c.instanceId} card={c} onContextMenu={preview(c)}>
              {canAttack && (
                <button
                  className={isSelected ? "primary" : ""}
                  onClick={() => setAttackingId(isSelected ? null : c.instanceId)}
                >
                  {isSelected ? "Choose…" : "Attack"}
                </button>
              )}
              {canTarget(c) && (
                <button className="danger" onClick={() => chooseTarget(c.instanceId)}>
                  ⚔️ Target
                </button>
              )}
              {canBlock && (
                <button onClick={() => respond(c.instanceId)}>Block</button>
              )}
            </Card>
          );
        })}
      </Zone>

      <Zone
        label="Mana zone"
        droppable={canDropMana}
        hint={dragMine && normalTurn && !p.hasCharged ? "Drop to charge" : ""}
        onDragOver={canDropMana ? (e) => e.preventDefault() : undefined}
        onDrop={dragMine ? onManaDrop : undefined}
      >
        {p.mana.map((c) => (
          <Card key={c.instanceId} card={c} onContextMenu={preview(c)} />
        ))}
      </Zone>

      <Zone label="Hand">
        {p.hand.map((c) => (
          <Card
            key={c.instanceId}
            card={c}
            draggable={normalTurn}
            onContextMenu={preview(c)}
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("text/plain", c.instanceId);
              setDrag({ card: c, ownerPid: pid });
            }}
            onDragEnd={() => setDrag(null)}
          />
        ))}
      </Zone>

      <Zone
        label="Graveyard"
        hint={p.graveyard.length ? "right-click for list" : ""}
        onContextMenu={
          p.graveyard.length
            ? (e) => {
                e.preventDefault();
                onOpenGrave(pid);
              }
            : undefined
        }
      >
        {p.graveyard.map((c) => (
          <Card
            key={c.instanceId}
            card={c}
            onContextMenu={(e) => {
              e.preventDefault();
              onOpenGrave(pid);
            }}
          />
        ))}
      </Zone>
    </div>
  );
}

function Zone({ label, children, droppable, hint, onDragOver, onDrop, onContextMenu }) {
  return (
    <div className={`zone ${droppable ? "droppable" : ""}`}>
      <div className="zone-label">
        {label}
        {hint && <span className="zone-hint"> · {hint}</span>}
      </div>
      <div
        className="zone-cards"
        onDragOver={onDragOver}
        onDrop={onDrop}
        onContextMenu={onContextMenu}
      >
        {children}
      </div>
    </div>
  );
}

// CardPreview shows a single card enlarged in the centre of the screen with a
// close (×) button at the card's top-right corner. Click the backdrop or press
// Escape to dismiss.
function CardPreview({ card, onClose }) {
  const [errored, setErrored] = useState(false);
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const src = errored ? "/images/cards/fallback.png" : card.imageUrl || "/images/cards/fallback.png";
  const abilities = [
    ...(card.abilities || []),
    ...((card.granted || []).map((g) => `${g.ability} (granted)`)),
  ];

  return (
    <div className="overlay" onClick={onClose}>
      <div className="preview" onClick={(e) => e.stopPropagation()} onContextMenu={(e) => e.preventDefault()}>
        <button className="preview-close" onClick={onClose} aria-label="Close">
          ×
        </button>
        <img
          className="preview-img"
          src={src}
          alt={card.name}
          onError={() => !errored && setErrored(true)}
        />
        <div className="preview-info">
          <h3>{card.name}</h3>
          <div className="preview-meta">
            {[card.civilization, card.type].filter(Boolean).join(" · ")} · Cost {card.cost}
            {card.type === "Creature" ? ` · Power ${card.power}` : ""}
          </div>
          {card.races && card.races.length > 0 && (
            <div className="preview-races">{card.races.join(" / ")}</div>
          )}
          {abilities.length > 0 && (
            <div className="preview-abilities">{abilities.join(", ")}</div>
          )}
          {card.text && <p className="preview-text">{card.text}</p>}
        </div>
      </div>
    </div>
  );
}

// GraveList shows all cards in a player's graveyard as a grid. Right-click (or
// click) any card to enlarge it.
function GraveList({ player, onPreview, onClose }) {
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div className="overlay" onClick={onClose}>
      <div className="grave-modal" onClick={(e) => e.stopPropagation()}>
        <div className="grave-modal-header">
          <h3>
            {player.name}&apos;s graveyard ({player.graveyard.length})
          </h3>
          <button className="preview-close static" onClick={onClose} aria-label="Close">
            ×
          </button>
        </div>
        <div className="grave-grid">
          {player.graveyard.map((c) => (
            <Card
              key={c.instanceId}
              card={c}
              onClick={() => onPreview(c)}
              onContextMenu={(e) => {
                e.preventDefault();
                onPreview(c);
              }}
            />
          ))}
        </div>
      </div>
    </div>
  );
}

function nameOf(state, pid) {
  return state.players[pid]?.name || pid;
}

// phaseLabel describes the furthest phase reached this turn. Earlier actions are
// locked once the phase advances (mana -> summon -> spells -> attack).
function phaseLabel(phase) {
  switch (phase) {
    case 0:
      return "Mana (can charge / summon / attack)";
    case 1:
      return "Summon (can summon / attack — mana locked)";
    case 2:
      return "Spells (attack only — mana & summon locked)";
    default:
      return "Attack (mana & summon locked)";
  }
}

// canAffordCard mirrors the backend mana rule: enough untapped mana to pay the
// cost, including at least one untapped mana of each required civilization.
function canAffordCard(card, mana) {
  const untapped = (mana || []).filter((m) => !m.tapped);
  if (untapped.length < card.cost) return false;
  const required = [...new Set((card.civilizations || []).filter(Boolean))];
  const used = new Set();
  for (const civ of required) {
    const pick = untapped.find(
      (m) => !used.has(m.instanceId) && (m.civilizations || []).includes(civ)
    );
    if (!pick) return false;
    used.add(pick.instanceId);
  }
  return used.size <= card.cost;
}

function labelCreature(state, pid, instanceId) {
  const p = state.players[pid];
  const c = (p?.battle || []).find((x) => x.instanceId === instanceId);
  return c ? `${c.name} (${c.power})` : "a creature";
}
