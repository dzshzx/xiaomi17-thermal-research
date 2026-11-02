#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Offline specification model for a future kernel-owned charge permission lease.
No device access, ioctl, threads, timers or hardware writes. kernel_tick() represents
an independent kernel timer callback; its existence on the phone is NOT assumed.
All parameters are mandatory fixture inputs, never deployment defaults.
"""
from dataclasses import dataclass


def integer(value, name, low=0, high=(1 << 63)-1):
    if type(value) is not int or not low <= value <= high:
        raise ValueError(name)
    return value


@dataclass(frozen=True)
class Policy:
    battery_cutoff_deci_c: int
    battery_rearm_deci_c: int
    cp_cutoff_deci_c: int
    cp_rearm_deci_c: int
    ttl_ms: int
    max_sample_age_ms: int
    current_limit_ma: int

    def __post_init__(self):
        for name in ('battery_cutoff_deci_c', 'battery_rearm_deci_c',
                     'cp_cutoff_deci_c', 'cp_rearm_deci_c'):
            integer(getattr(self, name), name, -1000, 2000)
        for source in ('battery', 'cp'):
            if getattr(self, source+'_rearm_deci_c') >= getattr(self, source+'_cutoff_deci_c'):
                raise ValueError(source+' hysteresis')
        integer(self.ttl_ms, 'ttl_ms', 1, 60000)
        integer(self.max_sample_age_ms, 'max_sample_age_ms', 1, self.ttl_ms)
        integer(self.current_limit_ma, 'current_limit_ma', 1, (1 << 31)-1)


@dataclass(frozen=True)
class Sample:
    value_deci_c: object
    at_ms: object
    ok: bool = True

    def fresh(self, now_ms, max_age):
        return (self.ok is True and type(self.value_deci_c) is int
                and -1000 <= self.value_deci_c <= 2000
                and type(self.at_ms) is int and 0 <= self.at_ms <= now_ms
                and now_ms-self.at_ms <= max_age)


@dataclass(frozen=True)
class Token:
    boot_id: str
    generation: int
    owner: str


@dataclass(frozen=True)
class Lease:
    token: Token
    policy: Policy
    deadline_ms: int


@dataclass(frozen=True)
class Decision:
    use_shadow: bool
    reason: str
    token: object
    stop_pending: bool


class PermissionLease:
    """Linearized single-writer model, not a lock/RCU implementation.
    An adapter must select stock/shadow under the same real lock as all table
    readers/writers and enforce stop completion separately from admission.
    """
    def __init__(self, source_identity, boot_id):
        if not source_identity or not boot_id:
            raise ValueError('identity')
        self.source_identity=source_identity
        self.boot_id=boot_id
        self.generation=0
        self.lease=None
        self.last_now_ms=0
        self.stop_pending=False
        self.stop_token=None
        self.admitted=False
        self.fault=None
        self.tripped=set()
        self.reason='stock'

    def _revoke(self, reason):
        if self.lease is not None:
            if self.admitted:
                self.stop_pending=True
                self.stop_token=self.lease.token
            self.lease=None
        self.admitted=False
        self.reason=reason

    def _clock(self, now_ms):
        integer(now_ms, 'now_ms')
        if now_ms < self.last_now_ms:
            self._revoke('clock regression')
            self.fault='clock regression'
            return False
        self.last_now_ms=now_ms
        return True

    def kernel_tick(self, now_ms):
        """Hypothetical independent callback; no user heartbeat needed here."""
        if not self._clock(now_ms):
            return
        if self.lease is not None and now_ms >= self.lease.deadline_ms:
            self._revoke('expired')

    def acquire(self, owner, policy, now_ms, expected_generation, identity):
        self.kernel_tick(now_ms)
        if identity != self.source_identity:
            self._revoke('source identity changed')
            self.fault='source identity changed'
            raise ValueError('identity')
        if (type(owner) is not str or not owner or not isinstance(policy, Policy)
                or type(expected_generation) is not int
                or expected_generation != self.generation):
            raise ValueError('owner/policy/generation')
        if self.fault or self.stop_pending or self.lease is not None:
            raise ValueError('busy or fault')
        if now_ms > (1 << 63)-1-policy.ttl_ms:
            raise ValueError('deadline overflow')
        self.generation+=1
        token=Token(self.boot_id, self.generation, owner)
        self.lease=Lease(token, policy, now_ms+policy.ttl_ms)
        self.reason='armed'
        return token

    def renew(self, token, now_ms):
        self.kernel_tick(now_ms)
        if self.lease is None or token != self.lease.token or self.stop_pending or self.fault:
            raise ValueError('stale or inactive token')
        ttl=self.lease.policy.ttl_ms
        if now_ms > (1 << 63)-1-ttl:
            self._revoke('deadline overflow')
            raise ValueError('deadline overflow')
        self.lease=Lease(token, self.lease.policy, now_ms+ttl)

    def revoke(self, token, now_ms, reason='withdraw'):
        self.kernel_tick(now_ms)
        if self.lease is None or token != self.lease.token:
            raise ValueError('stale or inactive token')
        self._revoke(reason)

    def stop_ack(self, token, success):
        if not self.stop_pending or token != self.stop_token:
            raise ValueError('stale stop acknowledgement')
        if success is not True:
            self.fault='stop unconfirmed'
            self.reason=self.fault
            return
        self.stop_pending=False
        self.stop_token=None
        # Explicit adapter/operator recovery is needed after any failure.
        self.reason='stock' if not self.fault else self.fault

    def _gate_reason(self, identity, enabled, charge_enabled, withdraw, current_cap_verified):
        """First stock-forcing gate in priority order; None leaves it to the samples."""
        if identity != self.source_identity:
            self.fault='source identity changed'
            return self.fault
        if self.fault:
            return self.fault
        if enabled is not True or charge_enabled is not True or withdraw is not False:
            return 'disabled/withdraw'
        if current_cap_verified is not True:
            return 'current cap unverified'
        if self.stop_pending:
            return 'stop pending'
        if self.lease is None:
            return self.reason
        return None

    def _threshold_reason(self, name, sample, p, reason):
        """Cutoff/hysteresis for one fresh sample; keeps an earlier reason otherwise."""
        if sample.value_deci_c >= getattr(p, name+'_cutoff_deci_c'):
            self.tripped.add(name)
            return name+' cutoff'
        if name in self.tripped:
            if sample.value_deci_c < getattr(p, name+'_rearm_deci_c'):
                self.tripped.remove(name)
            elif reason is None:
                return name+' hysteresis'
        return reason

    def _sample_reason(self, now_ms, battery, cp):
        p=self.lease.policy
        reason=None
        for name, sample in [('battery', battery), ('cp', cp)]:
            if not isinstance(sample, Sample) or not sample.fresh(now_ms, p.max_sample_age_ms):
                return name+' sample invalid'
            reason=self._threshold_reason(name, sample, p, reason)
        return reason

    def evaluate(self, now_ms, battery, cp, identity, *, enabled=True,
                 charge_enabled=True, withdraw=False, current_cap_verified=True):
        self.kernel_tick(now_ms)
        reason=self._gate_reason(identity, enabled, charge_enabled, withdraw,
                                 current_cap_verified)
        if reason is None:
            reason=self._sample_reason(now_ms, battery, cp)
        if reason is not None:
            self._revoke(reason)
            return Decision(False, reason, None, self.stop_pending)
        return Decision(True, 'lease valid', self.lease.token, False)

    def mark_admitted(self, token):
        """Record a successful shadow-gate decision, NOT CP-on confirmation."""
        if self.lease is None or token != self.lease.token or self.stop_pending or self.fault:
            raise ValueError('stale admission')
        self.admitted=True

    def status(self):
        return {'generation':self.generation, 'lease_live':self.lease is not None,
                'deadline_ms':self.lease.deadline_ms if self.lease else None,
                'stop_pending':self.stop_pending, 'fault':self.fault,
                'trip_sources':sorted(self.tripped), 'reason':self.reason}
