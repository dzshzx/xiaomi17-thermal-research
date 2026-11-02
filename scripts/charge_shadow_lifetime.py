#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Offline shadow-table lifecycle specification. Pure linearized state, no lock,
RCU, workqueue, CP readback, memory allocation or real driver integration.
Adapter MUST enroll status readers, retained aliases, workers and concurrent BAA
writers; changing only a root pointer does not implement this contract.
"""
from dataclasses import dataclass,field

@dataclass
class Shadow:
    epoch:int
    state:str='prepared'
    readers:set=field(default_factory=set)
    aliases:set=field(default_factory=set)
    workers:set=field(default_factory=set)
    writers:set=field(default_factory=set)
    stop_confirmed:bool=False
    grace_confirmed:bool=False
    fault:object=None

class Lifetime:
    def __init__(self):
        self.epoch=0;self.current=None;self.root='stock';self.permission=False
        self.objects={};self.seq=0;self.owner=None

    def _get(self,epoch):
        if type(epoch) is not int or epoch not in self.objects:
            raise ValueError('unknown epoch')
        obj=self.objects[epoch]
        if obj.state=='freed':raise ValueError('freed object')
        return obj

    def prepare(self,identity_matches,complete_shadow):
        if identity_matches is not True or complete_shadow is not True:
            raise ValueError('shadow identity/content incomplete')
        # One retained active/revoking generation at a time until all pins drain.
        if any(o.state!='freed' for o in self.objects.values()):
            raise ValueError('previous generation not retired')
        self.epoch+=1;self.objects[self.epoch]=Shadow(self.epoch)
        return self.epoch

    def publish(self,epoch,owner):
        o=self._get(epoch)
        if o.state!='prepared' or type(owner) is not str or not owner:
            raise ValueError('publish')
        self.owner=owner;self.current=epoch;self.root=epoch;self.permission=True;o.state='active'

    def admission(self,epoch):
        o=self._get(epoch)
        return self.permission and self.current==epoch and self.root==epoch and o.state=='active'

    def alias_attach(self,epoch,name):
        o=self._get(epoch)
        if not self.admission(epoch) or type(name) is not str or not name:
            raise ValueError('alias attach after revocation or bad name')
        o.aliases.add(name)

    def reader_enter(self,epoch,alias=None):
        o=self._get(epoch)
        if alias is None:
            if not self.admission(epoch):raise ValueError('new root reader blocked')
        elif alias not in o.aliases:
            raise ValueError('alias not held')
        self.seq+=1;handle=(epoch,self.seq);o.readers.add(handle);o.grace_confirmed=False
        return handle

    def reader_exit(self,handle):
        o=self._get(handle[0])
        if handle not in o.readers:raise ValueError('stale/double reader release')
        o.readers.remove(handle)

    def worker_enter(self,epoch,name):
        o=self._get(epoch)
        if not self.admission(epoch) or type(name) is not str or not name or name in o.workers:
            raise ValueError('new/duplicate shadow worker blocked')
        o.workers.add(name);o.grace_confirmed=False

    def worker_exit(self,epoch,name):
        o=self._get(epoch)
        if name not in o.workers:raise ValueError('stale worker')
        o.workers.remove(name)

    def writer_enter(self,epoch,name):
        o=self._get(epoch)
        if o.state!='active' or type(name) is not str or not name or name in o.writers:
            raise ValueError('new/duplicate writer blocked')
        o.writers.add(name);o.grace_confirmed=False

    def writer_exit(self,epoch,name):
        o=self._get(epoch)
        if name not in o.writers:raise ValueError('stale writer')
        o.writers.remove(name)

    def revoke(self,epoch):
        o=self._get(epoch)
        if o.state!='active' or self.current!=epoch:raise ValueError('revoke')
        # Atomic model event only: real timer/entry barriers are not implemented.
        self.permission=False;self.root='stock';self.current=None;o.state='revoking'
        o.grace_confirmed=False

    def stop_ack(self,epoch,cp_disabled,bus_safe):
        o=self._get(epoch)
        if o.state not in ('revoking','draining'):raise ValueError('stop ack phase')
        if cp_disabled is not True or bus_safe is not True:
            o.fault='stop/readback unconfirmed';return False
        if o.fault:return False
        o.stop_confirmed=True;o.state='draining';return True

    def alias_rebind_stock(self,epoch,name):
        o=self._get(epoch)
        if not o.stop_confirmed or o.fault or name not in o.aliases:
            raise ValueError('alias rebind requires confirmed stop and enrolled alias')
        o.aliases.remove(name);o.grace_confirmed=False

    def grace_ack(self,epoch):
        o=self._get(epoch)
        if (o.state!='draining' or not o.stop_confirmed or o.fault
                or o.aliases or o.readers or o.workers or o.writers):
            raise ValueError('grace before all users drained')
        o.grace_confirmed=True

    def collect(self,epoch):
        o=self._get(epoch)
        if (o.state!='draining' or o.fault or not o.stop_confirmed or not o.grace_confirmed
                or o.aliases or o.readers or o.workers or o.writers):
            raise ValueError('retirement blocked')
        o.state='freed'
        return True

    def status(self,epoch):
        o=self.objects[epoch]
        return {'epoch':epoch,'state':o.state,'permission':self.permission,'root':self.root,
                'readers':len(o.readers),'aliases':sorted(o.aliases),'workers':sorted(o.workers),
                'writers':sorted(o.writers),'stop_confirmed':o.stop_confirmed,
                'grace_confirmed':o.grace_confirmed,'fault':o.fault}


def stop_dispatch_context(context,executing_work_offset=None,held_driver_mutex=False):
    """Model precondition; offset 248 is from pinned vendor instructions.
    Passing this check is NOT proof all indirect callees/lock ordering are safe.
    """
    if context not in ('process','worker'):return False
    if executing_work_offset==248:return False
    if held_driver_mutex is not False:return False
    return True
