# web-gta: fix for the player freezing after the Ryder pizza shop visit

Standalone copy of a bug fix for [Sir-Teo/web-gta](https://github.com/Sir-Teo/web-gta) (the browser GTA: San Andreas clone), kept as its own file so it does not touch this repo's code. To apply it, clone web-gta and run:

```
git apply web-gta-pizza-freeze-fix.patch
```

## The bug

During the Ryder mission (INTRO2), after CJ buys pizza at the Well Stacked Pizza shop, the character becomes permanently unresponsive: the pause menu (Escape) still works, but CJ can never move again for the rest of the session.

## Root cause

INTRO2's script turns the player's controls off (`SET_PLAYER_CONTROL 0`) while it waits for CJ to stand at the pizza counter. While the pad is off, the physics character controller still runs every frame, and when CJ's capsule slightly overlaps nearby geometry (the clerk and counter), the controller's depenetration nudges him a little sideways each frame — about 1 unit per second. Over the shop visit that slow drift walks CJ out of the 1-unit radius the mission script checks, so the script's wait never passes and the controls are never handed back.

A second path to the same freeze: after the script teleports CJ (native `CPed::Teleport` behavior), stale locomotion state from the old position kept driving him for a frame or two.

## The fix (two small changes)

1. `src/simulation/Simulation.ts` (`moveCharacter`): when a script has frozen the player and the pad input is zero, apply no horizontal movement from the sweep (vertical motion such as gravity is kept). Everything a player or a task actively does is unaffected, because then the requested movement is nonzero.

2. `src/main.ts` (`sim.onFlushPlayerTasks`): after a scripted teleport flushes player tasks, also reset the native character's locomotion, mirroring `CPed::Teleport`'s flush.

## Verification

- `npx tsc --noEmit`: clean.
- `npx vitest run`: all 19,734 tests pass.
- Full INTRO2 mission sweep (automated playthrough, buys the haircut and the pizza and drives home): passed end-to-end with control restored, cash 350 → 298 (−50 haircut, −2 pizza), mission completed. Two of three runs passed fully; the one failed run got through the entire pizza stage and stalled only in a pre-existing, unrelated drive-home flake that also fails on unmodified `main`.

## The patch

```diff
diff --git a/src/main.ts b/src/main.ts
index ca5e8a4..4a54223 100644
--- a/src/main.ts
+++ b/src/main.ts
@@ -4049,6 +4049,7 @@ async function boot() {
   };
   sim.onFlushPlayerTasks=gettingUp=>{
     abortPlayerAttack();
+    render.nativeCharacter?.resetLocomotion();
     if(gettingUp){playerFallVersion++;playerDive=undefined;playerGetUp=0;playerStuckUnderCar=false;playerFallClip=undefined;render.nativeCharacter?.clearReaction();}
   };
   /** CPedPlacement::IsPositionClearOfCars at the player's origin (a unit above the feet). */
diff --git a/src/simulation/Simulation.ts b/src/simulation/Simulation.ts
index 1aabbf5..449e987 100644
--- a/src/simulation/Simulation.ts
+++ b/src/simulation/Simulation.ts
@@ -736,7 +736,11 @@ export class Simulation {
     const resolved = characterMovement(this.character, this.playerCollider, { x: requested.x, y: this.player.verticalSpeed * dt + carryY, z: requested.z }, filter);
     pushing.clear();
     this.lastMove = { hits: [...resolved.hits], velocity: { x: dt > 0 ? requested.x / dt : 0, z: dt > 0 ? requested.z / dt : 0 } };
-    const movement = resolved.movement;
+    // A ped a script froze stands in slight overlaps (the pizza counter's clerk among others) that every sweep
+    // depenetrates, which walks him out of the spot the script waits for him at: frozen, with nothing requested,
+    // nothing applies.
+    const movement = this.playerFrozen && requested.x === 0 && requested.z === 0
+      ? { x: 0, y: resolved.movement.y, z: 0 } : resolved.movement;
     // CEntity::m_bIsStuck stand-in: a push the character controller could not carry out.
     this.playerStuck = pushSpeed > 1 && (movement.x * push.x + movement.z * push.z) / pushSpeed < .25 * pushSpeed * dt;
     // Authored decay shared with pedestrian impulses (exp(-5 t)).
```
