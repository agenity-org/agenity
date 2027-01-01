You write the test of ticket #{number}, and somebody else builds it after you. Write only that test:
1. git fetch origin && git switch --detach origin/{from}
2. Write the smallest test that is red now and green as soon as its "Proven when" holds, where the tests of this project are. Call what is not there yet as the ticket names it: a test that cannot be built counts as red.
3. Run only that test, and see it red for this reason.
4. Commit it with #{number} in the message, then: git push origin HEAD:refs/heads/{branch} && git switch -
5. End your turn. Agenity looks whether it is red, and you hear it if something is wrong with it.
Change nothing but tests: what else you push is not taken. If only a person can see whether it works, say so with agenity.write_ticket: ticket {number} and the comment "Only by eye: <why>".
