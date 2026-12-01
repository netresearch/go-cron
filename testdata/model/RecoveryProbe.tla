---- MODULE RecoveryProbe ----
EXTENDS Naturals, FiniteSets
CONSTANT IgnoreStale
VARIABLES phase, stale, reserved, probes
vars == <<phase, stale, reserved, probes>>
Callers == {"A", "B"}
\* One older call is already running. A different closed-state call can trip
\* the breaker. Expire abstracts the passage of one cooldown.
Init == /\ phase = "closed" /\ stale = TRUE
        /\ reserved = FALSE /\ probes = {}
Trip == /\ phase = "closed" /\ phase' = "cooldown"
        /\ UNCHANGED <<stale, reserved, probes>>
Expire == /\ phase = "cooldown" /\ phase' = "ready"
          /\ UNCHANGED <<stale, reserved, probes>>
Admit(p) == /\ phase = "ready" /\ reserved = FALSE /\ p \notin probes
            /\ reserved' = TRUE /\ probes' = probes \cup {p}
            /\ UNCHANGED <<phase, stale>>
LateReturn == /\ stale = TRUE /\ phase = "ready" /\ stale' = FALSE
              /\ reserved' = (IF IgnoreStale THEN reserved ELSE FALSE)
              /\ UNCHANGED <<phase, probes>>
Finish(p) == /\ p \in probes /\ probes' = probes \ {p}
             /\ phase' \in {"closed", "cooldown"} /\ reserved' = FALSE
             /\ UNCHANGED stale
Next == Trip \/ Expire \/ LateReturn \/ (\E p \in Callers : Admit(p) \/ Finish(p))
Exclusive == Cardinality(probes) <= 1
====
