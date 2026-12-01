// the name as most DNS providers ask for it, without the domain
export function hostField(name: string, domain: string) {
  return name === domain ? '@' : name.endsWith(`.${domain}`) ? name.slice(0, -domain.length - 1) : name
}

// what a record is for, found from its name
export function purpose(name: string) {
  if (name.includes('._domainkey.')) {
    return {
      title: 'DKIM: signature',
      text: 'Publishes the public key. Receivers use it to verify that a message comes from your domain and was not changed.',
      tips: ['Paste the whole value on one line, without quotes.', 'The key belongs to the domain: if you change domain, publish the new record.'],
    }
  }
  if (name.startsWith('_dmarc.')) {
    return {
      title: 'DMARC: policy',
      text: 'Tells receivers what to do when SPF and DKIM fail, and where to send reports.',
      tips: ['p=none only observes: start with it.', 'When the reports show no failures of your own mail, move to p=quarantine and then p=reject.', 'The reports need a mailbox: this server receives none.'],
    }
  }
  return {
    title: 'SPF: allowed senders',
    text: 'Lists the servers that can send mail for your domain.',
    tips: ['A domain has only one SPF record. If one exists, add to it before its "all" instead of creating another.', '-all refuses every other server, ~all only marks it as suspicious.'],
  }
}

// the records of the domain typed in the form. The server creates the DKIM key
// when saving, so its value is known only for the saved domain.
export function dnsRecords(domain: string, direct: boolean, dkim?: string) {
  return [
    { name: domain, value: direct ? 'v=spf1 ip4:SERVER_IP -all' : '', pending: 'Given by the relay provider', note: direct ? 'Replace SERVER_IP with the public address of the server.' : 'Copy it from the account of the provider.' },
    { name: `roost._domainkey.${domain}`, value: dkim ?? '', pending: 'Created when you save', note: 'Some DNS providers split long values: it is normal.' },
    { name: `_dmarc.${domain}`, value: `v=DMARC1; p=none; rua=mailto:postmaster@${domain}`, pending: '', note: 'Change the address of the reports to a mailbox you read.' },
  ]
}
