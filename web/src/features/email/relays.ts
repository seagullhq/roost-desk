// SMTP accounts of known providers, to fill in the relay of Postfix
export const relays = [
  { name: 'Amazon SES', host: 'email-smtp.eu-west-1.amazonaws.com', port: 587, user: '', note: 'Change the region in the host if yours differs. Use the SMTP credentials created in SES, not the AWS keys.' },
  { name: 'Brevo', host: 'smtp-relay.brevo.com', port: 587, user: '', note: 'User and SMTP key are in the SMTP settings of the account.' },
  { name: 'Gmail', host: 'smtp.gmail.com', port: 587, user: '', note: 'The user is the full address and the password is an app password. Gmail may replace the sender with that address.' },
  { name: 'Mailgun', host: 'smtp.mailgun.org', port: 587, user: '', note: 'Use the SMTP user of your domain. EU accounts use smtp.eu.mailgun.org.' },
  { name: 'Resend', host: 'smtp.resend.com', port: 587, user: 'resend', note: 'The user is resend and the password is an API key.' },
  { name: 'SendGrid', host: 'smtp.sendgrid.net', port: 587, user: 'apikey', note: 'The user is apikey and the password is an API key.' },
]
