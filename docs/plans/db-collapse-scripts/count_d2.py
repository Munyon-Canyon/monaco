import subprocess,sys
allt=subprocess.run(['python3','-I','/private/tmp/claude-501/s/115261688832/scratchpad/tables.py','migrations'],capture_output=True,text=True).stdout.split()[1:]
cut={
 'referrals (P3a)':'referral_clicks referral_codes referrals',
 'feed + follows + contacts (P3c)':'feed_cabals feed_likes feed_memberships feed_mutes feed_objects feed_reactions follows contact_matches asset_price_moves',
 'comment extras (P3c)':'comment_attachments comment_poll_options comment_poll_votes comment_reactions',
 'chat extras (P3d)':'chat_message_attachments chat_message_reactions chat_poll_options chat_poll_votes',
 'small flows (P3e)':'dev_x_links catch_up_state weekly_ledgers weekly_ledger_skips notification_broadcasts call_board_lead_changes',
 'pre-IPO + CoinGecko (D3, MAR1)':'pre_ipo_profiles pre_ipo_rounds company_facts coingecko_usage',
 'EVM + router (D4, TRA1)':'evm_deposit_forwards evm_swap_locks evm_simulation_account treasury_evm_wallets sell_bridge_fees treasury_in_transit trade_routes trade_steps',
 'unused (P4)':'price_backfills admins',
 'sessions (IDE2)':'user_sessions revoked_sessions',
 'system ping (OPS4)':'system_pings',
 'two-person approval (OPS1)':'admin_approvals',
 'activity table (TRE2)':'cabal_activity',
 'close reminders (GOV2)':'proposal_close_reminders',

}
cutset=set()
for k,v in cut.items():
  for t in v.split():
    assert t in allt,t; assert t not in cutset,t; cutset.add(t)
  print(f'{len(v.split()):3d}  {k}')
kept=[t for t in allt if t not in cutset]
print('before',len(allt),'cut',len(cutset),'after cuts',len(kept))
# collapses: old tables -> new table
col=[
 ('cabal_messages feed_comments','comments'),
 ('proposal_voters votes','ballots'),
 ('user_wallets treasury_wallets','wallets'),
 ('deposits deposit_candidates','deposits'),
 ('deposit_watch_wallets deposit_watch_accounts treasury_watch_cursors treasury_token_account_cursors','watched_accounts'),
 ('withdrawals withdrawal_authorizations','withdrawals'),
 ('cash_out_jobs cashout_sell_plans','cash_out_jobs'),
 ('assets asset_listings asset_volumes','assets'),
 ('admin_actions swap_operator_actions','admin_actions'),
 ('cabals cabal_winddowns','cabals'),
 ('cabal_pauses notify_reminder_cursor','ops_settings'),
 ('users notification_preferences','users'),
 ('leaderboard_entries call_board_entries','leaderboard_entries'),('leaderboard_runs call_board_runs','leaderboard_runs'),('ranking_triggers call_board_triggers','ranking_triggers'),('calls cabal_calls','calls'),
]
final=set(kept)
for old,new in col:
  o=old.split()
  for t in o: assert t in final,t; final.discard(t)
  final.add(new)
  print(f'  {len(o)} -> 1  {new}')
print('after collapses',len(final))
print(' '.join(sorted(final)))
