import { useState } from "react";

// Fallback images by card kind, used if a real scan is missing.
const FALLBACK = "/images/cards/fallback.png";
const FALLBACK_BY_TYPE = {
  Creature: "/images/cards/default-creature.png",
  Spell: "/images/cards/default-spell.png",
};

// Card renders a single card using its real scan image, with small overlays for
// game state (tapped / summoning sickness / blocker) and optional action
// buttons. If the scan fails to load it falls back to a placeholder so every
// card always renders with an image.
export default function Card({
  card,
  faceDown = false,
  draggable = false,
  onDragStart,
  onDragEnd,
  onContextMenu,
  onClick,
  children,
}) {
  const [errored, setErrored] = useState(false);

  if (faceDown) {
    return (
      <div className="card card-facedown" title="Shield">
        <div className="card-back" />
      </div>
    );
  }

  const fallback = FALLBACK_BY_TYPE[card.type] || FALLBACK;
  const src = errored ? fallback : card.imageUrl || fallback;
  const abilities = [
    ...(card.abilities || []),
    ...((card.granted || []).map((g) => g.ability)),
  ];
  const has = (a) => abilities.includes(a);

  return (
    <div
      className={`card ${card.tapped ? "tapped" : ""} ${draggable ? "draggable" : ""} ${
        onClick ? "clickable" : ""
      }`}
      draggable={draggable}
      onDragStart={draggable ? onDragStart : undefined}
      onDragEnd={draggable ? onDragEnd : undefined}
      onContextMenu={onContextMenu}
      onClick={onClick}
      title={`${cardTooltip(card)}\n\n(right-click to enlarge)`}
    >
      <img
        className="card-img"
        src={src}
        alt={card.name}
        onError={() => !errored && setErrored(true)}
      />
      <div className="card-badges">
        {has("Blocker") && <span className="badge badge-blocker" title="Blocker">B</span>}
        {has("DoubleBreaker") && <span className="badge badge-breaker" title="Double breaker">2x</span>}
        {has("TripleBreaker") && <span className="badge badge-breaker" title="Triple breaker">3x</span>}
        {has("Slayer") && <span className="badge badge-slayer" title="Slayer">S</span>}
        {has("ShieldTrigger") && <span className="badge badge-trigger" title="Shield trigger">ST</span>}
        {card.summoningSick && <span className="badge badge-sick">zZ</span>}
        {card.tapped && <span className="badge badge-tapped">T</span>}
      </div>
      {children && <div className="card-actions">{children}</div>}
    </div>
  );
}

function cardTooltip(card) {
  const parts = [
    `${card.name} — ${card.civilization || ""} ${card.type}`.trim(),
    `Cost ${card.cost}${card.type === "Creature" ? ` · Power ${card.power}` : ""}`,
  ];
  if (card.races && card.races.length) parts.push(card.races.join(" / "));
  if (card.text) parts.push("\n" + card.text);
  return parts.join("\n");
}
