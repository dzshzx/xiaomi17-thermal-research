#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Deterministic lifecycle interleavings and static evidence parser checks."""
import copy,itertools,unittest
from charge_shadow_lifetime import Lifetime,stop_dispatch_context
from audit_charge_lifetime import parse_asm,track,anchor

# One release operation per pin taken by pinned_epoch(); insertion order is the
# permutation alphabet of Lifetimes.test_all_release_orderings.
RELEASES={
    'reader':lambda c,e,h:c.reader_exit(h),
    'alias':lambda c,e,h:c.alias_rebind_stock(e,'D+3064'),
    'worker':lambda c,e,h:c.worker_exit(e,'monitor'),
    'writer':lambda c,e,h:c.writer_exit(e,'BAA'),
    'stop':lambda c,e,h:c.stop_ack(e,True,True),
    'grace':lambda c,e,h:c.grace_ack(e),
}

def pinned_epoch():
    """Published, revoked epoch still held by one alias, reader, worker and writer."""
    c=Lifetime();e=c.prepare(True,True);c.publish(e,'fixture')
    c.alias_attach(e,'D+3064');h=c.reader_enter(e,'D+3064')
    c.worker_enter(e,'monitor');c.writer_enter(e,'BAA');c.revoke(e)
    return c,e,h

def retirement_ready(o):
    return (o.stop_confirmed and o.grace_confirmed and not o.readers and not o.aliases and not o.workers and not o.writers)

def finish_outstanding(c,e,h):
    """Release whatever pinned_epoch() pins remain, in a valid order."""
    o=c.objects[e]
    if not o.stop_confirmed:c.stop_ack(e,True,True)
    if 'D+3064' in o.aliases:c.alias_rebind_stock(e,'D+3064')
    if h in o.readers:c.reader_exit(h)
    if 'monitor' in o.workers:c.worker_exit(e,'monitor')
    if 'BAA' in o.writers:c.writer_exit(e,'BAA')
    if not o.grace_confirmed:c.grace_ack(e)

class Lifetimes(unittest.TestCase):
    def setUp(self):
        self.c=Lifetime();self.e=self.c.prepare(True,True);self.c.publish(self.e,'fixture-owner')
    def revoke(self):self.c.revoke(self.e)
    def stop(self):self.assertTrue(self.c.stop_ack(self.e,True,True))
    def test_active_admission(self):self.assertTrue(self.c.admission(self.e))
    def test_root_swap_blocks_new_admission(self):
        self.revoke();self.assertFalse(self.c.admission(self.e));self.assertEqual(self.c.root,'stock')
    def test_root_swap_not_free(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.collect(self.e)
    def test_retained_alias_blocks_free(self):
        self.c.alias_attach(self.e,'D+3064');self.revoke();self.stop()
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
    def test_existing_status_reader_pins_retired_shadow(self):
        self.c.alias_attach(self.e,'D+3064');self.revoke()
        h=self.c.reader_enter(self.e,'D+3064');self.stop();self.c.alias_rebind_stock(self.e,'D+3064')
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
        self.c.reader_exit(h);self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_root_reader_blocked_after_revoke(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.reader_enter(self.e)
    def test_alias_attach_blocked_after_revoke(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.alias_attach(self.e,'late')
    def test_alias_rebind_requires_stop(self):
        self.c.alias_attach(self.e,'D+3064');self.revoke()
        with self.assertRaises(ValueError):self.c.alias_rebind_stock(self.e,'D+3064')
    def test_cp_ack_failure_pins_shadow(self):
        self.revoke();self.assertFalse(self.c.stop_ack(self.e,False,True))
        self.assertFalse(self.c.stop_ack(self.e,True,True))
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
    def test_adapter_voltage_unconfirmed(self):
        self.revoke();self.assertFalse(self.c.stop_ack(self.e,True,False))
    def test_ack_boolean_strict(self):
        self.revoke();self.assertFalse(self.c.stop_ack(self.e,1,1))
    def test_grace_ack_before_stop(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
    def test_no_replacement_before_retirement(self):
        self.revoke();self.stop()
        with self.assertRaises(ValueError):self.c.prepare(True,True)
    def test_successful_retirement_allows_next_epoch(self):
        self.revoke();self.stop();self.c.grace_ack(self.e);self.c.collect(self.e)
        e2=self.c.prepare(True,True);self.c.publish(e2,'fixture-owner')
        self.assertEqual(e2,2);self.assertTrue(self.c.admission(e2))
    def test_old_ack_not_applied_to_new_epoch(self):
        self.revoke();self.stop();self.c.grace_ack(self.e);self.c.collect(self.e)
        e2=self.c.prepare(True,True);self.c.publish(e2,'fixture-owner')
        with self.assertRaises(ValueError):self.c.stop_ack(self.e,True,True)
        self.assertTrue(self.c.admission(e2))
    def test_status_reader_after_alias_detach_blocked(self):
        self.c.alias_attach(self.e,'D+3064');self.revoke();self.stop();self.c.alias_rebind_stock(self.e,'D+3064')
        with self.assertRaises(ValueError):self.c.reader_enter(self.e,'D+3064')
    def test_worker_pin_blocks_retirement(self):
        self.c.worker_enter(self.e,'monitor');self.revoke();self.stop()
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
        self.c.worker_exit(self.e,'monitor');self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_writer_pin_blocks_retirement(self):
        self.c.writer_enter(self.e,'BAA');self.revoke();self.stop()
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
        self.c.writer_exit(self.e,'BAA');self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_duplicate_worker_not_silently_coalesced(self):
        self.c.worker_enter(self.e,'monitor')
        with self.assertRaises(ValueError):self.c.worker_enter(self.e,'monitor')
    def test_duplicate_writer_not_silently_coalesced(self):
        self.c.writer_enter(self.e,'BAA')
        with self.assertRaises(ValueError):self.c.writer_enter(self.e,'BAA')
    def test_new_worker_rejected(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.worker_enter(self.e,'late')
    def test_new_writer_rejected(self):
        self.revoke()
        with self.assertRaises(ValueError):self.c.writer_enter(self.e,'late')
    def test_double_reader_exit(self):
        h=self.c.reader_enter(self.e);self.c.reader_exit(h)
        with self.assertRaises(ValueError):self.c.reader_exit(h)
    def test_bad_shadow_never_published(self):
        for identity,complete in [(False,True),(True,False),(True,1)]:
            c=Lifetime()
            with self.assertRaises(ValueError):c.prepare(identity,complete)
            self.assertFalse(c.permission)
    def test_all_release_orderings(self):
        # Six completion operations: all 720 schedules keep memory live while
        # any enrolled reader/alias/work/writer/stop/grace condition is pending.
        for order in itertools.permutations(RELEASES):
            c,e,h=pinned_epoch()
            for event in order:
                try:RELEASES[event](c,e,h)
                except ValueError:pass # Failed early operation must be retried.
                if retirement_ready(c.objects[e]):
                    self.assertTrue(c.collect(e));break
                with self.assertRaises(ValueError):c.collect(e)
            # Complete prerequisites still outstanding in a valid order.
            if c.objects[e].state!='freed':
                finish_outstanding(c,e,h)
                self.assertTrue(c.collect(e))

class Contexts(unittest.TestCase):
    def test_timer_rejected(self):self.assertFalse(stop_dispatch_context('timer'))
    def test_probe_rejected(self):self.assertFalse(stop_dispatch_context('probe'))
    def test_atomic_rejected(self):self.assertFalse(stop_dispatch_context('atomic'))
    def test_vfc_self_cancel_rejected(self):self.assertFalse(stop_dispatch_context('worker',248))
    def test_monitor_does_not_self_cancel_vfc(self):self.assertTrue(stop_dispatch_context('worker',40))
    def test_process_requires_no_adapter_held_mutex(self):self.assertFalse(stop_dispatch_context('process',held_driver_mutex=True))
    def test_dedicated_worker_precondition(self):self.assertTrue(stop_dispatch_context('worker'))

class StaticParser(unittest.TestCase):
    text="""Disassembly of section .text:
0000000000000000 <fixture>:
 0: aa0003f3 mov x19, x0
 4: 9136e260 add x0, x19, #0xdb8
 8: 94000000 bl 0 <misleading-label>
 8: R_AARCH64_CALL26 mutex_lock
 c: f945fe68 ldr x8, [x19, #3064]
"""
    blob=bytes.fromhex('f30300aa60e236910000009468fe45f9')
    def test_verify_bytes(self):
        items,by=parse_asm(self.text,{'.text':self.blob});self.assertEqual(len(items),4)
    def test_bad_machine_bytes_rejected(self):
        with self.assertRaises(ValueError):parse_asm(self.text,{'.text':b'\0'*16})
    def test_relocation_beats_label(self):
        items,_=parse_asm(self.text,{'.text':self.blob});calls,events=track(items,{'x0':0})
        self.assertEqual(calls[0]['target'],'mutex_lock');self.assertEqual(calls[0]['x0_driver_offset'],3512)
        self.assertEqual(events[-1]['driver_offset'],3064)
    def test_work_relative_seed(self):
        items,_=parse_asm(self.text,{'.text':self.blob});_,events=track(items,{'x0':40})
        self.assertEqual(events[-1]['driver_offset'],3104)
    def test_stale_anchor_rejected(self):
        _,by=parse_asm(self.text,{'.text':self.blob})
        with self.assertRaises(ValueError):anchor(by,'fixture',0,'str','x19, x0')

if __name__=='__main__':unittest.main(verbosity=2)
