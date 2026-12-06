// Drift: the one state machine every form follows: the enter card, Save my
// card, Change password and Delete account (docs/design/form-states.md).
// Pure data, so tools/e2e/unit/forms.test.mjs checks every move.
//
// editing  the person is filling it in
// invalid  submit was pressed and a field is wrong; nothing was sent
// sending  the request is out; submit and tabs are locked, so it goes once
// refused  the server said no (or could not be reached); the reason shows
// done     it went through; most forms close, a desk form stays to go again
export const FORM = {
  editing: { invalid: 'invalid', send: 'sending' },
  invalid: { edit: 'editing', invalid: 'invalid', send: 'sending' },
  sending: { done: 'done', refused: 'refused' },
  refused: { edit: 'editing', invalid: 'invalid', send: 'sending' },
  done: { edit: 'editing', invalid: 'invalid', send: 'sending' },
};

// isFormLocked: while a request is out, nothing in the form may change it.
export const isFormLocked = (state) => state === 'sending';
