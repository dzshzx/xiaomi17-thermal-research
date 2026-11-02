#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Bind the static integration matrix to the cooperative lifecycle model.

Each matrix row names the model API it needs; every access family is replayed
as a pinned user on one epoch and the model must block grace/collect until that
exact family is released. Pure model; no driver, kernel or runtime involvement.
Run with MATRIX=<matrix.json> to check a freshly generated matrix; otherwise the
archived matrix is used. The static shape (counts/anchors) is pinned so ELF
drift or table drift fails here instead of silently passing.
"""
import itertools,json,os,unittest
from pathlib import Path
from charge_shadow_lifetime import Lifetime,stop_dispatch_context

ROOT=Path(__file__).resolve().parent
DEFAULT=ROOT.parent/'data'/'charge-integration-matrix'/'20261006'/'matrix.json'
PINNED_COUNTS={'alias_access_points':20,'reader_points':16,'alias_stores':3,'work_items':5,
               'baa_indirect_dispatch_sites':3,'matrix_rows':10,'rows_not_implemented':9}
PINNED_ANCHORS={('mca_quick_charge_get_status','0x3a4c'),('mca_quick_charge_start_charging','0x988c'),
                ('mca_quick_charge_regulation','0x6958'),('mca_qc_quick_charge_regulation','0x6538'),
                ('mca_quick_charge_can_tbat_do_charge','0x8638'),('mca_quick_get_parallel_volt_para','0x8800'),
                ('mca_quick_get_parallel_volt_para','0x8844'),('mca_quick_charge_select_stage','0x63cc'),
                ('mca_quick_charge_regulation','0x6f30'),('mca_quick_charge_vfc_work','0x27a0')}

def load():
    return json.loads(Path(os.environ.get('MATRIX',DEFAULT)).read_text())

class Shape(unittest.TestCase):
    def setUp(self):self.m=load()
    def test_counts_pinned(self):self.assertEqual(self.m['counts'],PINNED_COUNTS)
    def test_anchor_presence(self):
        have={(r['function'],r['address']) for r in self.m['access_points']}
        self.assertTrue(PINNED_ANCHORS<=have,PINNED_ANCHORS-have)
    def test_every_alias_access_is_driver_based_or_excluded(self):
        for r in self.m['access_points']:
            if r['role']=='not_alias_D+3064':self.assertFalse(r['base_is_driver_pointer'])
            else:self.assertTrue(r['base_is_driver_pointer'],r)
    def test_slot_collision_is_the_only_exclusion(self):
        ex=[r for r in self.m['access_points'] if not r['base_is_driver_pointer']]
        self.assertEqual([(r['function'],r['address']) for r in ex],[('mca_quick_charge_vfc_work','0x27a0')])
    def test_remove_does_not_drain_workers(self):
        self.assertFalse(self.m['remove']['cancels_work']);self.assertEqual(self.m['remove']['calls'],['mca_sysfs_remove_link_group'])
    def test_baa_reachable_only_through_ops_slot(self):
        b=self.m['baa'];self.assertEqual(b['direct_bl_in_quickchg'],0);self.assertEqual(b['ops_slot_offset'],72)
        self.assertEqual({c['function'] for c in b['indirect_callers_in_smart'] if c['kind']=='dispatch'},{'smart_charge_file_close'})
    def test_model_api_exists_for_every_row(self):
        for row in self.m['matrix']:
            for api in row['model_api']:
                self.assertTrue(hasattr(Lifetime,api) or api=='stop_dispatch_context',(row['row'],api))
    def test_no_row_claims_implementation(self):
        self.assertEqual({r['adapter_status'] for r in self.m['matrix']},{'not_implemented','not_applicable'})

class Binding(unittest.TestCase):
    """Each access family pins the epoch; collection must wait for that family."""
    def setUp(self):
        self.m=load();self.c=Lifetime();self.e=self.c.prepare(True,True);self.c.publish(self.e,'fixture-owner')
        self.aliases=['D+3064','D+3080','D+3088']
        for a in self.aliases:self.c.alias_attach(self.e,a)
    def rows(self,name):return next(r for r in self.m['matrix'] if r['row']==name)
    def drain_to_grace(self):
        self.c.revoke(self.e);self.assertTrue(self.c.stop_ack(self.e,True,True))
        for a in self.aliases:self.c.alias_rebind_stock(self.e,a)
    def test_each_reader_point_pins(self):
        points=[r for r in self.m['access_points'] if r['role']=='reader']
        self.assertEqual(len(points),16)
        for p in points:
            alias='D+%d'%p['slot'];h=self.c.reader_enter(self.e,alias)
            self.c.revoke(self.e);self.assertTrue(self.c.stop_ack(self.e,True,True))
            for a in self.aliases:self.c.alias_rebind_stock(self.e,a)
            with self.assertRaises(ValueError):self.c.grace_ack(self.e)
            self.c.reader_exit(h);self.c.grace_ack(self.e);self.c.collect(self.e)
            self.setUp()
    def test_parallel_slots_are_independent_aliases(self):
        self.c.revoke(self.e);self.assertTrue(self.c.stop_ack(self.e,True,True))
        self.c.alias_rebind_stock(self.e,'D+3064');self.c.alias_rebind_stock(self.e,'D+3080')
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
        self.c.alias_rebind_stock(self.e,'D+3088');self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_each_work_item_pins(self):
        for w in self.m['work_items']:
            self.c.worker_enter(self.e,w['callback']);self.drain_to_grace()
            with self.assertRaises(ValueError):self.c.grace_ack(self.e)
            self.c.worker_exit(self.e,w['callback']);self.c.grace_ack(self.e);self.c.collect(self.e);self.setUp()
    def test_stop_cannot_run_inside_vfc(self):
        vfc=next(w for w in self.m['work_items'] if w['callback']=='mca_quick_charge_vfc_work')
        self.assertEqual(vfc['driver_offset'],248);self.assertEqual(self.m['stop_cancels']['arg'],'x0, x19, #0xf8')
        self.assertFalse(stop_dispatch_context('worker',executing_work_offset=vfc['driver_offset']))
        for w in self.m['work_items']:
            if w['driver_offset']!=248:self.assertTrue(stop_dispatch_context('worker',executing_work_offset=w['driver_offset']))
    def test_baa_writer_pins_and_blocks_after_revoke(self):
        self.c.writer_enter(self.e,'baa:smart_charge_file_close');self.drain_to_grace()
        with self.assertRaises(ValueError):self.c.grace_ack(self.e)
        with self.assertRaises(ValueError):self.c.writer_enter(self.e,'baa:late')
        self.c.writer_exit(self.e,'baa:smart_charge_file_close');self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_remove_row_requires_explicit_worker_drain(self):
        for w in self.m['work_items']:self.c.worker_enter(self.e,w['callback'])
        self.drain_to_grace()
        with self.assertRaises(ValueError):self.c.collect(self.e)
        for w in self.m['work_items']:self.c.worker_exit(self.e,w['callback'])
        self.c.grace_ack(self.e);self.c.collect(self.e)
    def test_mixed_family_release_orders(self):
        h=self.c.reader_enter(self.e,'D+3064');self.c.worker_enter(self.e,'mca_quick_charge_monitor_work')
        self.c.writer_enter(self.e,'baa');self.c.revoke(self.e);self.assertTrue(self.c.stop_ack(self.e,True,True))
        steps={'r':lambda:self.c.reader_exit(h),'w':lambda:self.c.worker_exit(self.e,'mca_quick_charge_monitor_work'),
               'b':lambda:self.c.writer_exit(self.e,'baa'),'a':lambda:[self.c.alias_rebind_stock(self.e,a) for a in self.aliases]}
        count=0
        for order in itertools.permutations('rwba'):
            self.setUp();h=self.c.reader_enter(self.e,'D+3064');self.c.worker_enter(self.e,'mca_quick_charge_monitor_work')
            self.c.writer_enter(self.e,'baa');self.c.revoke(self.e);self.assertTrue(self.c.stop_ack(self.e,True,True))
            steps['r']=lambda h=h:self.c.reader_exit(h)
            for k in order:
                with self.assertRaises(ValueError):self.c.grace_ack(self.e)
                steps[k]()
            self.c.grace_ack(self.e);self.c.collect(self.e);count+=1
        self.assertEqual(count,24)

if __name__=='__main__':unittest.main()
