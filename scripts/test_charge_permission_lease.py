#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Deterministic offline failure injection. No device nodes or kernel calls."""
import dataclasses
import random
import unittest
from charge_permission_lease import Policy, Sample, Token, PermissionLease

IDENTITY='fixture-driver-and-table-digest'
# Synthetic values only; none are approved charging settings.
P=Policy(503,483,850,800,1000,100,1000)

class LeaseTests(unittest.TestCase):
    def setUp(self):
        self.c=PermissionLease(IDENTITY, 'fixture-boot-A')
        self.t=self.c.acquire('controller-A',P,0,0,IDENTITY)

    def evaluate(self, now=1, battery=490, cp=400, **kw):
        return self.c.evaluate(now,Sample(battery,now),Sample(cp,now),IDENTITY,**kw)

    def active(self):
        self.assertTrue(self.evaluate().use_shadow)
        self.c.mark_admitted(self.t)

    def test_inside_interval(self): self.assertTrue(self.evaluate().use_shadow)
    def test_fractional_degree_below_cutoff(self): self.assertTrue(self.evaluate(battery=502).use_shadow)
    def test_exact_cutoff(self): self.assertFalse(self.evaluate(battery=503).use_shadow)
    def test_above_cutoff(self): self.assertFalse(self.evaluate(battery=800).use_shadow)
    def test_cp_cutoff(self): self.assertFalse(self.evaluate(cp=850).use_shadow)
    def test_last_ms(self): self.assertTrue(self.evaluate(now=999).use_shadow)
    def test_exact_deadline(self): self.assertFalse(self.evaluate(now=1000).use_shadow)

    def test_controller_death_independent_expiry(self):
        self.active(); self.c.kernel_tick(1000)
        self.assertIsNone(self.c.lease); self.assertTrue(self.c.stop_pending)

    def test_suspend_jump(self):
        self.active(); self.c.kernel_tick(100000)
        self.assertIsNone(self.c.lease); self.assertTrue(self.c.stop_pending)

    def test_renew_before_expiry(self):
        self.c.renew(self.t,999); self.assertEqual(self.c.lease.deadline_ms,1999)
    def test_renew_at_expiry_rejected(self):
        with self.assertRaises(ValueError): self.c.renew(self.t,1000)
    def test_stale_owner_renew(self):
        with self.assertRaises(ValueError): self.c.renew(Token('fixture-boot-A',1,'other'),1)
    def test_second_owner_busy(self):
        with self.assertRaises(ValueError): self.c.acquire('other',P,1,1,IDENTITY)

    def test_old_generation_cannot_revoke_new_lease(self):
        self.c.revoke(self.t,1)
        new=self.c.acquire('controller-B',P,2,1,IDENTITY)
        with self.assertRaises(ValueError): self.c.revoke(self.t,3)
        self.assertEqual(self.c.lease.token,new)

    def test_stale_generation_acquire(self):
        self.c.revoke(self.t,1)
        with self.assertRaises(ValueError): self.c.acquire('controller-B',P,2,0,IDENTITY)

    def test_boot_token_not_reused(self):
        other=PermissionLease(IDENTITY,'fixture-boot-B')
        other.acquire('controller-A',P,0,0,IDENTITY)
        with self.assertRaises(ValueError): other.renew(self.t,1)

    def test_disable(self): self.assertFalse(self.evaluate(enabled=False).use_shadow)
    def test_charge_disable(self): self.assertFalse(self.evaluate(charge_enabled=False).use_shadow)
    def test_withdraw(self): self.assertFalse(self.evaluate(withdraw=True).use_shadow)
    def test_current_cap_unconfirmed(self): self.assertFalse(self.evaluate(current_cap_verified=False).use_shadow)
    def test_missing_battery(self): self.assertFalse(self.evaluate(battery=None).use_shadow)
    def test_missing_cp(self): self.assertFalse(self.evaluate(cp=None).use_shadow)
    def test_sample_read_error(self):
        d=self.c.evaluate(1,Sample(490,1,False),Sample(400,1),IDENTITY)
        self.assertFalse(d.use_shadow)
    def test_exact_max_age(self):
        self.assertTrue(self.c.evaluate(100,Sample(490,0),Sample(400,0),IDENTITY).use_shadow)
    def test_stale_battery(self):
        self.assertFalse(self.c.evaluate(101,Sample(490,0),Sample(400,101),IDENTITY).use_shadow)
    def test_stale_cp(self):
        self.assertFalse(self.c.evaluate(101,Sample(490,101),Sample(400,0),IDENTITY).use_shadow)
    def test_future_sample(self):
        self.assertFalse(self.c.evaluate(1,Sample(490,2),Sample(400,1),IDENTITY).use_shadow)
    def test_boolean_temperature(self): self.assertFalse(self.evaluate(battery=True).use_shadow)
    def test_out_of_range_temperature(self): self.assertFalse(self.evaluate(battery=100000).use_shadow)

    def test_identity_change(self):
        self.active()
        d=self.c.evaluate(2,Sample(490,2),Sample(400,2),'changed')
        self.assertFalse(d.use_shadow); self.assertTrue(self.c.stop_pending)
        self.assertEqual(self.c.fault,'source identity changed')

    def test_clock_regression(self):
        self.active(); self.c.kernel_tick(0)
        self.assertIsNone(self.c.lease); self.assertIsNotNone(self.c.fault)
    def test_negative_clock(self):
        with self.assertRaises(ValueError): self.c.kernel_tick(-1)

    def test_pending_stop_blocks_rearm(self):
        self.active(); self.c.revoke(self.t,2)
        with self.assertRaises(ValueError): self.c.acquire('controller-A',P,3,1,IDENTITY)

    def test_stop_ack_success(self):
        self.active(); self.c.revoke(self.t,2); self.c.stop_ack(self.t,True)
        self.assertFalse(self.c.stop_pending)
        self.c.acquire('controller-A',P,3,1,IDENTITY)

    def test_stop_ack_failure_stays_fault(self):
        self.active(); self.c.revoke(self.t,2); self.c.stop_ack(self.t,False)
        self.assertTrue(self.c.stop_pending); self.assertEqual(self.c.fault,'stop unconfirmed')
        self.c.stop_ack(self.t,True)
        with self.assertRaises(ValueError): self.c.acquire('controller-A',P,3,1,IDENTITY)

    def test_old_stop_ack_cannot_clear_new_epoch(self):
        self.active(); self.c.revoke(self.t,2)
        with self.assertRaises(ValueError): self.c.stop_ack(Token('old',1,'controller-A'),True)
        self.assertTrue(self.c.stop_pending)

    def test_pending_stop_never_admits(self):
        self.active(); self.c.revoke(self.t,2)
        self.assertFalse(self.evaluate(now=3).use_shadow)

    def test_battery_hysteresis_strict(self):
        self.evaluate(battery=503)
        self.c.acquire('controller-A',P,2,1,IDENTITY)
        self.assertFalse(self.evaluate(now=2,battery=483).use_shadow)
        self.c.acquire('controller-A',P,3,2,IDENTITY)
        self.assertTrue(self.evaluate(now=3,battery=482).use_shadow)

    def test_cp_hysteresis_strict(self):
        self.evaluate(cp=850)
        self.c.acquire('controller-A',P,2,1,IDENTITY)
        self.assertFalse(self.evaluate(now=2,cp=800).use_shadow)
        self.c.acquire('controller-A',P,3,2,IDENTITY)
        self.assertTrue(self.evaluate(now=3,cp=799).use_shadow)

    def test_trip_sources_independent(self):
        self.evaluate(battery=503,cp=850)
        self.assertEqual(self.c.tripped,{'battery','cp'})
        self.c.acquire('controller-A',P,2,1,IDENTITY)
        self.assertFalse(self.evaluate(now=2,battery=482,cp=800).use_shadow)
        self.assertEqual(self.c.tripped,{'cp'})

    def test_policy_invalid(self):
        for fields in [{'ttl_ms':0},{'ttl_ms':60001},{'max_sample_age_ms':1001},
                       {'battery_rearm_deci_c':503},{'cp_rearm_deci_c':850},
                       {'current_limit_ma':0},{'current_limit_ma':True},
                       {'battery_cutoff_deci_c':50.3}]:
            with self.subTest(fields=fields), self.assertRaises(ValueError):
                dataclasses.replace(P,**fields)

    def test_deadline_overflow(self):
        self.c.revoke(self.t,1)
        with self.assertRaises(ValueError): self.c.acquire('controller-A',P,(1<<63)-2,1,IDENTITY)

    def test_fault_not_cleared_by_clock_progress(self):
        self.c.kernel_tick(2); self.c.kernel_tick(1); self.c.kernel_tick(3)
        with self.assertRaises(ValueError): self.c.acquire('controller-A',P,4,1,IDENTITY)

    def test_valid_decision_does_not_claim_hardware_running(self):
        self.evaluate(); self.assertFalse(self.c.admitted)
        self.c.revoke(self.t,2); self.assertFalse(self.c.stop_pending)

    def test_stale_admission_rejected(self):
        self.c.revoke(self.t,1)
        with self.assertRaises(ValueError): self.c.mark_admitted(self.t)

    def test_seeded_trace_invariant(self):
        rng=random.Random(8850)
        for _ in range(2000):
            c=PermissionLease(IDENTITY,'seeded-fixture')
            t=c.acquire('controller',P,0,0,IDENTITY)
            now=rng.randrange(0,2000);b=rng.randrange(450,900);cp=rng.randrange(350,1000)
            age=rng.randrange(0,150)
            d=c.evaluate(now,Sample(b,max(0,now-age)),Sample(cp,now),IDENTITY)
            if d.use_shadow:
                self.assertLess(now,1000);self.assertLess(b,503);self.assertLess(cp,850)
                self.assertLessEqual(min(age,now),100);self.assertFalse(c.stop_pending)

if __name__=='__main__': unittest.main(verbosity=2)
