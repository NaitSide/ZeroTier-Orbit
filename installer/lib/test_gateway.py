"""Isolated controller and host tests. No network or root privileges required."""
import copy
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from types import SimpleNamespace

import gateway as gw


class GatewayTest(unittest.TestCase):
    network = 'abcdeabcde000001'
    node = 'abcdeabcde'

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        base = Path(directory.name)
        self.row = {'private': True, 'routes': [{'target': '10.0.77.0/24', 'via': None}]}
        self.local = None
        self.member = None
        self.fail_start = False
        self.fail_publish = False
        self.calls = []
        self.enterContext(patch.multiple(gw, BASE=base, SCRIPT=base/'script', UNIT=base/'unit',
            SYSCTL=base/'sysctl', STATE=base/'state', run=self.run_fake, api=self.api_fake))
        self.enterContext(patch.object(gw.shutil, 'which', return_value='/fake'))

    def run_fake(self, args, check=True):
        self.calls.append(args)
        result = SimpleNamespace(returncode=0, stdout='')
        if '-nL' in args:
            result.returncode = 1
        if args[0] == 'sysctl':
            result.stdout = '1'
        if args[:2] == ['ip', '-j']:
            result.stdout = json.dumps([{'dev': 'eth0', 'dst': 'default'}])
        if args[:2] == ['systemctl', 'enable'] and self.fail_start:
            raise gw.GatewayError('simulated start failure')
        return result

    def api_fake(self, path, data=None, optional=False, method=None):
        net = 'controller/network/' + self.network
        if path == 'controller/network':
            return [self.network]
        if path == 'status':
            return {'address': self.node}
        if path == 'network':
            return [self.local] if self.local else []
        if path == net:
            self.row.update(data or {})
            if data and self.fail_publish and gw.default_routes(self.row['routes']):
                raise gw.GatewayError('simulated lost response')
            return copy.deepcopy(self.row)
        if path == net + '/member':
            return {}
        if path == net + '/member/' + self.node:
            if method == 'DELETE':
                self.member = None
            elif data:
                self.member = dict(data)
            return self.member
        if path == 'network/' + self.network:
            self.local = None if method == 'DELETE' else dict(data, status='OK', nwid=self.network,
                portDeviceName='zttest', assignedAddresses=['10.0.77.1/24'])
            return self.local
        self.fail(path)

    def request(self, action):
        return gw.control({'action': action, 'network': self.network})

    def test_roundtrip(self):
        before = copy.deepcopy(self.row)
        self.assertFalse(self.request('status')['configured'])
        self.assertTrue(self.request('enable')['healthy'])
        self.assertEqual(self.row['routes'][-1], gw.exit_route('10.0.77.1'))
        self.assertFalse(self.local['allowDefault'])
        self.assertIn('169.254.0.0/16', gw.SCRIPT.read_text())
        self.assertIn('INPUT -j ' + gw.LOCAL, gw.SCRIPT.read_text())
        self.assertTrue(gw.load_state()['protect_host'])
        self.assertIn('error', self.request('enable'))
        self.assertIn('error', gw.control({'action': 'disable', 'network': 'f'*16}))
        self.assertFalse(self.request('disable')['configured'])
        self.assertEqual(before, self.row)
        self.assertIsNone(self.local)
        self.assertIsNone(self.member)
        self.assertFalse(gw.STATE.exists())

    def test_new_gateway_filters_host_traffic(self):
        self.request('enable')
        rules = gw.SCRIPT.read_text().split('stop)')[0]
        self.assertIn('if [ "yes" = yes ]', rules)
        chain = f'rule filter {gw.LOCAL} -i zttest'
        self.assertLess(rules.index(chain + ' -m conntrack --ctstate ESTABLISHED,RELATED -j RETURN'),
                        rules.index(chain + ' -j DROP'))
        self.assertIn('-I INPUT 1 -j ' + gw.LOCAL, rules)
        self.assertIn(['iptables', '-w', '-C', gw.LOCAL, '-i', 'zttest', '-j', 'DROP'], self.calls)

    def test_existing_gateway_keeps_previous_host_policy(self):
        self.local = dict(nwid=self.network, portDeviceName='zttest', status='OK',
                          allowManaged=True, allowDefault=False, assignedAddresses=['10.0.77.1/24'])
        self.member = dict(authorized=True, name='node', ipAssignments=['10.0.77.1'], noAutoAssignIps=True)
        before = copy.deepcopy((self.local, self.member, self.row))
        self.assertTrue(self.request('enable')['healthy'])
        self.assertFalse(gw.load_state()['protect_host'])
        self.assertIn('if [ "no" = yes ]', gw.SCRIPT.read_text())
        self.assertFalse(any('INPUT' in call for call in self.calls))
        self.assertFalse(self.request('disable')['configured'])
        self.assertEqual(before, (self.local, self.member, self.row))

    def test_gateway_detects_incomplete_state(self):
        gw.SCRIPT.write_text('# interrupted setup')
        with self.assertRaises(gw.GatewayError):
            self.request('guard')
        self.assertEqual([], self.calls)

    def test_lost_controller_response(self):
        self.fail_publish = True
        with self.assertRaises(gw.GatewayError):
            self.request('enable')
        self.assertFalse(gw.default_routes(self.row['routes']))
        self.assertIsNone(self.local)
        self.assertFalse(self.request('status')['configured'])

    def test_failure_rolls_back(self):
        self.fail_start = True
        with self.assertRaises(gw.GatewayError):
            self.request('enable')
        self.assertIsNone(self.local)
        self.assertIsNone(self.member)
        self.assertIn([str(gw.SCRIPT), 'stop'], self.calls)
        self.assertFalse(self.request('status')['configured'])
        self.assertFalse(gw.default_routes(self.row['routes']))

    def test_rejects_unsafe_requests_before_host_changes(self):
        self.assertIn('error', self.request('apply'))
        self.assertIn('error', gw.control({'action':'enable','network':self.network,'wan':'eth0'}))
        self.row['private'] = False
        self.assertIn('error', self.request('enable'))
        self.row['private'] = True
        self.row['routes'].append(gw.exit_route('10.0.77.3'))
        self.assertIn('error', self.request('enable'))
        self.row['routes'].pop()
        self.row['ipAssignmentPools'] = [{'ipRangeStart':'10.0.77.1','ipRangeEnd':'10.0.77.9'}]
        self.assertIn('error', self.request('enable'))
        self.assertEqual([], self.calls)

    def test_preserves_later_changes(self):
        self.request('enable')
        manual = gw.exit_route('10.0.77.4')
        self.row['routes'][-1] = manual
        self.assertFalse(self.request('status')['healthy'])
        self.assertTrue(self.request('disable')['warning'])
        self.assertIn(manual, self.row['routes'])


if __name__ == '__main__':
    unittest.main()
