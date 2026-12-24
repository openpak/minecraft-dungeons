package gameserver

import (
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Verified GameplayCue tags extracted from Switch v1.2.2.0 Config/tags/SpicewoodCues.ini
// and Config/tags/GameplayCues.ini.
const (
	cueDeathGeneric         = "GameplayCue.SW.Death.Generic"
	cueExplosionCreeper     = "GameplayCue.SW.Explosion.Creeper"
	cueGeomancerPillar      = "GameplayCue.SW.Trigger.Explosion.GeomancerPillar"
	cuePotionHealth         = "GameplayCue.SW.Trigger.Potion.Health"
	cueRallyingHorn         = "GameplayCue.SW.Trigger.RallyingHorn"
	cueSoulHarvester        = "GameplayCue.SW.Trigger.SoulHarvester"
	cueDeathcapMushroom     = "GameplayCue.SW.Trigger.DeathcapMushroom"
	cueTotemOfRegeneration  = "GameplayCue.SW.Trigger.TotemOfRegeneration"
	cueCorruptedBeaconHit   = "GameplayCue.SW.Artifact.CorruptedBeacon.Hit"
	cueBodySlamRipple       = "GameplayCue.SW.Ability.Ripple.BodySlam"
	cueSoulStompRipple      = "GameplayCue.SW.Ability.Ripple.SoulStomp"
	cueExplosiveStrike      = "GameplayCue.SW.Trigger.Weapon.ExplosiveStrike"
	cueEmeraldPickup        = "GameplayCue.SW.Emerald.Pickup"
	cueSpringstonePickup    = "GameplayCue.SW.Springstone.Pickup"
	cueSoulDrop             = "GameplayCue.SW.Soul.Drop"
	cueSoulPickup           = "GameplayCue.SW.Soul.Pickup"
	cuePotBreakEmerald      = "GameplayCue.SW.Prop.PotBreak.Small.Emerald"
	cuePotBreakSpringstone  = "GameplayCue.SW.Prop.PotBreak.Small.Springstone"
	cuePickupDefault        = "GameplayCue.Trigger.Pickup.Default"
	cueStatusWebbed         = "GameplayCue.SW.StatusEffect.Webbed"
	cueSentinelEnrage       = "GameplayCue.SW.SentinelEnrage"
)

// broadcastGameplayCue invokes USWAbilitySystemComponent::Multicast_ExecuteReliableGameplayCue
// (FieldNetIndex=59, 0x90e4628) on targetActorGUID's AbilitySystem subobject
// across every peer that currently has an open ActorChannel for targetActorGUID.
func (s *session) broadcastGameplayCue(targetActorGUID, targetASCGUID uint64, cueTag string, params ue5.GameplayCueParams) {
	if targetActorGUID == 0 || targetASCGUID == 0 || cueTag == "" {
		return
	}
	type target struct {
		p   *cleanPeer
		ch  uint32
		seq uint32
	}
	var targets []target
	s.mu.Lock()
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		if ch, ok := p.actorChByGUID[targetActorGUID]; ok {
			targets = append(targets, target{p: p, ch: ch, seq: p.nextChSeqLocked(ch)})
		}
	}
	s.mu.Unlock()

	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildASCExecuteReliableGameplayCueBunch(t.ch, t.seq, targetASCGUID, cueTag, params))
	}
}

// sendHeroGameplayCue executes a reliable GameplayCue on peer's own Hero
// AbilitySystem (visible to both the owning Hero and any co-op teammates who
// have peer's Hero ActorChannel open).
func (s *session) sendHeroGameplayCue(peer *cleanPeer, cueTag string, loc ue5.Vec3, magnitude float32) {
	if peer == nil || cueTag == "" {
		return
	}
	s.mu.Lock()
	heroGUID := peer.heroGUID
	ascGUID := peer.heroASCGUID
	s.mu.Unlock()
	s.broadcastGameplayCue(heroGUID, ascGUID, cueTag, ue5.GameplayCueParams{
		RawMagnitude:   magnitude,
		HasLocation:    true,
		Location:       loc,
		InstigatorGUID: heroGUID,
	})
}

// cueForArtifact maps a Spicewood artifact TypeTag to its retail GameplayCue.
func cueForArtifact(artTag string) string {
	switch artTag {
	case "SW.Item.Artifact.RallyingHorn":
		return cueRallyingHorn
	case "SW.Item.Artifact.SoulHarvester":
		return cueSoulHarvester
	case "SW.Item.Artifact.DeathcapMushroom":
		return cueDeathcapMushroom
	case "SW.Item.Artifact.TotemOfRegeneration", "SW.Item.Artifact.TotemOfShielding":
		return cueTotemOfRegeneration
	case "SW.Item.Artifact.CorruptedBeacon":
		return cueCorruptedBeaconHit
	default:
		return cueRallyingHorn
	}
}
