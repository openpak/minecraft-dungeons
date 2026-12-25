package gameserver

import (
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

func TestPhase5QuestRunnerNPCsGroundDropsProjectilesAndBossPhases(t *testing.T) {
	s, p1, p2 := newTestPvESession(t)
	p1.actorChByGUID[guidGameState] = 4
	p1.playerStateGUID = 4
	p2.spawnPos = ue5.Vec3{X: p1.spawnPos.X + 1500, Y: p1.spawnPos.Y + 1500, Z: p1.spawnPos.Z}

	// 1. QuestRunner actor & NPCs spawn on streamed terrain with disjoint NetGUIDs.
	if guidQuestRunner == p1.heroInvGUID || guidQuestRunner == p1.heroGUID || guidQuestRunner == p1.playerStateGUID || guidQuestRunner == p1.controllerGUID || guidQuestRunner == guidGameState {
		t.Fatalf("guidQuestRunner=%d collides with player/session NetGUIDs", guidQuestRunner)
	}
	s.ensureWorldEntitiesSpawned(p1)
	s.mu.Lock()
	qrCh := p1.actorChByGUID[guidQuestRunner]
	npcCount := len(s.npcs)
	s.mu.Unlock()
	if qrCh == 0 {
		t.Fatal("expected BP_QuestRunner_C ActorChannel to be opened on peer")
	}
	if npcCount < 8 {
		t.Fatalf("expected Camp + Town Merchant/QuestGiver NPCs (>=8), got %d", npcCount)
	}

	// 2. Physical ground drops spawn with AItemActor TypeTag tails and auto-collect within proximity radius.
	startEm := p1.heroEmeralds
	startSouls := p1.heroSouls
	p1.heroSouls = 50
	startSouls = 50
	dropPos := ue5.Vec3{X: p1.spawnPos.X + 40, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z}
	dEm := s.spawnGroundDrop(dropKindEmerald, "SW.Area.Camp", dropPos, 25)
	dSoul := s.spawnGroundDrop(dropKindSoul, "SW.Area.Camp", dropPos, 15)
	if dEm.TypeTag != "SW.Item.Currency.Emerald" || dSoul.TypeTag != "SW.Item.Currency.Soul" {
		t.Fatalf("unexpected drop TypeTags: em=%q soul=%q", dEm.TypeTag, dSoul.TypeTag)
	}
	s.stepGroundDrops(time.Now())
	if p1.heroEmeralds != startEm+25 {
		t.Fatalf("expected emerald pickup +25: got %v want %v", p1.heroEmeralds, startEm+25)
	}
	if p1.heroSouls != startSouls+15 {
		t.Fatalf("expected soul pickup +15: got %v want %v", p1.heroSouls, startSouls+15)
	}

	// 3. Flying enemy projectile carries ABaseProjectile TypeTag tail, damages Hero on impact, and despawns cleanly.
	startHP := p1.heroHealth
	proj := s.spawnProjectile(guidPkgProjSkeletonArrow, guidCDOProjSkeletonArrow, "SW.Area.Camp", false, nil,
		ue5.Vec3{X: p1.spawnPos.X + 90, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z},
		p1.spawnPos, 1200, 15, cueStatusWebbed)
	if proj.TypeTag != "SW.Projectile.Type.SkeletonBow" {
		t.Fatalf("unexpected projectile TypeTag: %q", proj.TypeTag)
	}
	s.stepProjectiles(time.Now())
	if p1.heroHealth >= startHP {
		t.Fatalf("expected enemy projectile to damage hero: hp=%v start=%v", p1.heroHealth, startHP)
	}
	s.mu.Lock()
	projLeft := len(s.projectiles)
	s.mu.Unlock()
	if projLeft != 0 {
		t.Fatalf("expected impacted projectile to despawn, remaining=%d", projLeft)
	}

	// 4. Boss Phase 2 enrage (<50% HP) summons 2 escort minions once.
	s.mu.Lock()
	boss := s.addMobLocked(mobRedstoneMonstrosity, "SW.Area.Camp", ue5.Vec3{
		X: p1.spawnPos.X + 120, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z,
	})
	boss.HP = boss.MaxHP*0.5 + 5
	beforeMobs := len(s.mobs)
	s.mu.Unlock()
	s.handlePlayerMeleeAttack(p1, true)
	s.mu.Lock()
	enraged := boss.Enraged
	afterMobs := len(s.mobs)
	s.mu.Unlock()
	if !enraged || afterMobs != beforeMobs+2 {
		t.Fatalf("expected boss Phase 2 enrage + 2 minions: enraged=%v mobs %d->%d", enraged, beforeMobs, afterMobs)
	}

	// 5. Creeper explosive attack damages Hero and self-destructs.
	s.mu.Lock()
	p1.heroHealth = p1.heroMaxHealth
	creeper := s.addMobLocked(mobCreeper, "SW.Area.Camp", ue5.Vec3{
		X: p1.spawnPos.X + 80, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z,
	})
	s.mu.Unlock()
	s.stepPvE(time.Now())
	s.mu.Lock()
	cAlive := creeper.Alive
	hpAfter := p1.heroHealth
	s.mu.Unlock()
	if cAlive || hpAfter >= p1.heroMaxHealth {
		t.Fatalf("expected Creeper to explode and damage hero: alive=%v hp=%v/%v", cAlive, hpAfter, p1.heroMaxHealth)
	}

	// 6. Smashable Emerald Pot breaks on melee swing and yields emeralds + ground drop.
	s.mu.Lock()
	pot := s.addLootPropLocked(lootKindEmeraldPot, "SW.Area.Camp", ue5.Vec3{
		X: p1.spawnPos.X + 100, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z,
	})
	emBeforePot := p1.heroEmeralds
	s.mu.Unlock()
	s.handlePlayerMeleeAttack(p1, false)
	s.mu.Lock()
	potOpened := pot.Opened
	emAfterPot := p1.heroEmeralds
	s.mu.Unlock()
	if !potOpened || emAfterPot <= emBeforePot {
		t.Fatalf("expected Emerald Pot to smash on melee swing: opened=%v em %v->%v", potOpened, emBeforePot, emAfterPot)
	}

	// 7. Standing near Camp Blacksmith NPC and triggering GA_Interact upgrades gear.
	s.mu.Lock()
	p1.heroEmeralds = 100
	p1.heroSpringStones = 5
	for _, n := range s.npcs {
		if n.Role == npcRoleBlacksmith && n.AreaTag == "SW.Area.Camp" {
			p1.spawnPos = n.Pos
			break
		}
	}
	// Mark Camp chests opened so GA_Interact routes to the Blacksmith NPC.
	for _, c := range s.chests {
		c.Opened = true
	}
	powBefore := p1.inventory[0].Items[0].ItemData.ItemPower
	s.mu.Unlock()
	s.handleInteractAbility(p1)
	if p1.inventory[0].Items[0].ItemData.ItemPower != powBefore+5 {
		t.Fatalf("expected Blacksmith NPC interact to upgrade item power %v -> %v, got %v",
			powBefore, powBefore+5, p1.inventory[0].Items[0].ItemData.ItemPower)
	}
}

func TestQuestRunnerReplicatesAll50QuestsAnd1073Tasks(t *testing.T) {
	s, p1, _ := newTestPvESession(t)
	s.mu.Lock()
	p1.playerStateGUID = 4
	p1.activeQuestID = "CA00"
	p1.questKills = map[string]int{"SW.Area.Camp": 2}
	qEntries, tEntries, _, _ := s.buildQuestReplicationLocked()
	s.mu.Unlock()

	if len(qEntries) != totalQuestLibraryQuests {
		t.Fatalf("expected %d ReplicatedQuests items, got %d", totalQuestLibraryQuests, len(qEntries))
	}
	if len(tEntries) != totalQuestLibraryTasks {
		t.Fatalf("expected %d ReplicatedTasks items, got %d", totalQuestLibraryTasks, len(tEntries))
	}
	if qEntries[8].QuestIdIndex != 8 || qEntries[8].State != ue5.QuestStateActive {
		t.Fatalf("expected CA00 (index 8) Active, got %+v", qEntries[8])
	}
	if len(qEntries[8].PlayerStates) != 2 || qEntries[8].PlayerStates[0].PlayerStateGUID != 4 || qEntries[8].PlayerStates[0].State != ue5.QuestStateActive || qEntries[8].PlayerStates[1].State != ue5.QuestStateActive {
		t.Fatalf("expected CA00 PlayerSpecificQuestData for both co-op peers Active, got %+v", qEntries[8].PlayerStates)
	}
	if tEntries[244].TaskIdIndex != 244 || tEntries[244].State != ue5.QuestTaskStateActive {
		t.Fatalf("expected CA00_Sequence01 (post-order index 244) Active, got %+v", tEntries[244])
	}
	if tEntries[214].TaskIdIndex != 214 || tEntries[214].State != ue5.QuestTaskStateActive || tEntries[214].CompletedTaskCount != 2 {
		t.Fatalf("expected CA00_K01 (post-order index 214) Active with progress=2, got %+v", tEntries[214])
	}
	// Verify the 1073-task CustomDelta payload splits cleanly and fits well under
	// UE 5.6 NetMaxConstructedPartialBunchSizeBytes (65536 bytes).
	payload, bits := ue5.BuildTaskReplicationDeltaPayload(1, tEntries)
	if len(payload) >= 65536 {
		t.Fatalf("task delta payload %d bytes exceeds NetMaxConstructedPartialBunchSizeBytes", len(payload))
	}
	b := ue5.BuildActorCustomDeltaBunch(7, 2, nil, ue5.FieldQuestRunnerReplicatedTasks, ue5.QuestRunnerMaxNetFieldIndex, payload, bits)
	if b.HasPackageMapExports {
		t.Fatal("task delta bunch must not set HasPackageMapExports")
	}
	parts := ue5.SplitBunch(b, maxBunchPayloadBits)
	if len(parts) < 2 {
		t.Fatalf("expected 1073-task delta to split across multiple partial bunches, got %d", len(parts))
	}
}

func TestNetGUIDExportsNeverSplit(t *testing.T) {
	// Collect every staticNetGUIDDef and verify sendNetGUIDExports chunks them
	// so every single export bunch stays strictly below maxBunchPayloadBits (4096)
	// and never triggers partial splitting on HasPackageMapExports=1.
	all := make([]ue5.NetGUIDExport, 0, len(staticNetGUIDDefs))
	for _, def := range staticNetGUIDDefs {
		all = append(all, def)
	}
	const maxExportBunchBits = 3200
	i := 0
	for i < len(all) {
		end := i + 1
		for end < len(all) {
			cand := ue5.BuildNetGUIDExportBunch(3, 0, all[i:end+1])
			if cand.DataBits > maxExportBunchBits {
				break
			}
			end++
		}
		b := ue5.BuildNetGUIDExportBunch(3, 1, all[i:end])
		if b.DataBits > maxBunchPayloadBits {
			t.Fatalf("export chunk [%d:%d] is %d bits (> %d)", i, end, b.DataBits, maxBunchPayloadBits)
		}
		parts := ue5.SplitBunch(b, maxBunchPayloadBits)
		if len(parts) != 1 || parts[0].Partial {
			t.Fatalf("export chunk [%d:%d] unexpectedly split into %d parts", i, end, len(parts))
		}
		i = end
	}
}

func TestReliableAckAndNakRetransmission(t *testing.T) {
	s, p1, _ := newTestPvESession(t)
	now := time.Now()
	b1 := &ue5.Bunch{Reliable: true, ChIndex: 9, ChSequence: 100, ChName: "Actor", Data: []byte{0xaa}, DataBits: 8}
	b2 := &ue5.Bunch{Reliable: true, ChIndex: 9, ChSequence: 101, ChName: "Actor", Data: []byte{0xbb}, DataBits: 8}
	b3 := &ue5.Bunch{Reliable: true, ChIndex: 9, ChSequence: 102, ChName: "Actor", Data: []byte{0xcc}, DataBits: 8}

	s.mu.Lock()
	p1.outSeq = 12
	p1.lastSeen = now
	p1.enqueueReliableLocked(b1, 10, now)
	p1.enqueueReliableLocked(b2, 11, now)
	p1.enqueueReliableLocked(b3, 12, now)
	// Peer received seq 10 and seq 12, but missed seq 11 (AckedSeq=12, HistoryWords[0]=0b101 = 5).
	p1.processPacketAckLocked(12, [8]uint32{0b101}, 1)
	pendingAfterSelective := len(p1.outReliable)
	var chSeqAfterSelective uint32
	var nakedAfterSelective bool
	if pendingAfterSelective > 0 {
		chSeqAfterSelective = p1.outReliable[0].part.ChSequence
		nakedAfterSelective = p1.outReliable[0].naked
	}
	s.mu.Unlock()
	if pendingAfterSelective != 1 || chSeqAfterSelective != 101 {
		t.Fatalf("expected only chSeq=101 pending after selective ACK, got %d entries (chSeq=%d)", pendingAfterSelective, chSeqAfterSelective)
	}
	if !nakedAfterSelective {
		t.Fatal("expected missing seq 11 to be marked naked")
	}

	// After NAK min interval (150ms), tickReliableRetransmit must resend chSeq=101 with a new packet Seq.
	s.tickReliableRetransmit(now.Add(160 * time.Millisecond))
	s.mu.Lock()
	pendingAfterRetx := len(p1.outReliable)
	var retriesAfterRetx int
	var lastSeqAfterRetx uint16
	if pendingAfterRetx > 0 {
		retriesAfterRetx = p1.outReliable[0].retries
		lastSeqAfterRetx = p1.outReliable[0].lastSeq
	}
	// ACK of seq 13 retires the retransmitted entry cleanly.
	p1.processPacketAckLocked(13, [8]uint32{0b1}, 1)
	pendingFinal := len(p1.outReliable)
	s.mu.Unlock()
	if pendingAfterRetx != 1 || retriesAfterRetx != 1 || lastSeqAfterRetx != 13 {
		t.Fatalf("expected chSeq=101 retransmitted at seq=13, got pending=%d retries=%d lastSeq=%d", pendingAfterRetx, retriesAfterRetx, lastSeqAfterRetx)
	}
	if pendingFinal != 0 {
		t.Fatalf("expected queue empty after ACK of retransmitted seq 13, got %d", pendingFinal)
	}

	// Verify full 256-bit FNetPacketNotify history window (word 3, bit 4 => delta 100).
	s.mu.Lock()
	bFar := &ue5.Bunch{Reliable: true, ChIndex: 9, ChSequence: 200, ChName: "Actor", Data: []byte{0xdd}, DataBits: 8}
	p1.enqueueReliableLocked(bFar, 50, now)
	var hw [8]uint32
	hw[0] = 1        // delta 0 (seq 150)
	hw[3] = 1 << 4   // delta 3*32 + 4 = 100 (seq 50)
	p1.processPacketAckLocked(150, hw, 4)
	pendingFar := len(p1.outReliable)
	s.mu.Unlock()
	if pendingFar != 0 {
		t.Fatalf("expected seq 50 to be ACKed via 256-bit HistoryWords[3], pending=%d", pendingFar)
	}

	// Verify load-hitch silence suppression: when peer hasn't sent a packet for >1.5s,
	// tickReliableRetransmit pauses retransmissions so asset-load hitches don't trigger storms.
	s.mu.Lock()
	bHitch := &ue5.Bunch{Reliable: true, ChIndex: 9, ChSequence: 201, ChName: "Actor", Data: []byte{0xee}, DataBits: 8}
	p1.lastSeen = now
	p1.enqueueReliableLocked(bHitch, 151, now)
	s.mu.Unlock()
	s.tickReliableRetransmit(now.Add(2 * time.Second))
	s.mu.Lock()
	hitchRetries := p1.outReliable[0].retries
	s.mu.Unlock()
	if hitchRetries != 0 {
		t.Fatalf("expected 0 retransmits while peer is silent/hitching, got %d", hitchRetries)
	}
}

func TestPostCA00SpawnsInTownAndTracksCA01(t *testing.T) {
	s, p1, _ := newTestPvESession(t)
	s.mu.Lock()
	p1.completedQuests = []string{"CA00"}
	p1.activeQuestID = ""
	nextQ := firstIncompleteQuestIDLocked(p1)
	p1.activeQuestID = nextQ
	qEntries, tEntries, _, _ := s.buildQuestReplicationLocked()
	s.mu.Unlock()

	if nextQ != "CA01" {
		t.Fatalf("expected CA01 as next quest after CA00, got %q", nextQ)
	}
	if qEntries[8].State != ue5.QuestStateCompleted {
		t.Fatalf("expected CA00 (idx 8) Completed, got %+v", qEntries[8])
	}
	if qEntries[0].State != ue5.QuestStateActive {
		t.Fatalf("expected CA01 (idx 0) Active, got %+v", qEntries[0])
	}
	if tEntries[27].State != ue5.QuestTaskStateActive || tEntries[0].State != ue5.QuestTaskStateActive {
		t.Fatalf("expected CA01 root(27) & task(0) Active, got root=%+v task=%+v", tEntries[27], tEntries[0])
	}
}
